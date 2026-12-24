package models

import (
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"

	"github.com/august-dev/august/backend/internal/secrets"
	"github.com/august-dev/august/backend/internal/store"
	"github.com/august-dev/august/backend/internal/testutil"

	"github.com/august-dev/august/runner/llm"
	"github.com/august-dev/august/runner/llm/llmtest"
)

// env is an org and a user, and a Service; local lets providers be private.
type env struct {
	db   *store.Store
	svc  *Service
	org  uuid.UUID
	user uuid.UUID
}

func newEnv(t *testing.T, local bool) env {
	t.Helper()
	db := testutil.NewStore(t)
	sec, err := secrets.New(db, make([]byte, secrets.KeyBytes))
	if err != nil {
		t.Fatal(err)
	}
	u, err := db.CreateUser(t.Context(), store.CreateUserParams{Email: "ada@example.com"})
	if err != nil {
		t.Fatal(err)
	}
	return env{
		db: db, org: testutil.NewFixture(t, db, "acme", 1).Org.ID, user: u.ID,
		svc: New(Options{Store: db, Secrets: sec, AllowPrivate: local}),
	}
}

func (e env) put(t *testing.T, s llm.Settings) error {
	t.Helper()
	_, _, err := e.svc.Put(t.Context(), e.org, e.user, s)
	return err
}

func TestPutAndGet(t *testing.T) {
	t.Parallel()
	e := newEnv(t, false)
	if _, _, err := e.svc.Get(t.Context(), e.org); !errors.Is(err, ErrNone) {
		t.Fatalf("before: %v", err)
	}
	read := decimal.RequireFromString("0.05")
	set := llm.Settings{
		Provider: "kimi", Key: "sk-secret", Model: "kimi-k3", Models: map[string]string{"judge": "small"},
		Prices: map[string]llm.TokenPrice{
			"kimi-k3": {Input: decimal.RequireFromString("0.6"), Output: decimal.RequireFromString("2.5"), CacheRead: &read},
			"small":   {},
		},
	}
	if err := e.put(t, set); err != nil {
		t.Fatal(err)
	}
	p, row, err := e.svc.Get(t.Context(), e.org)
	if err != nil || p.Models["judge"] != "small" || p.Models["explore"] != "kimi-k3" || p.Settings().Key != "sk-secret" {
		t.Fatalf("get: %+v, %v", p, err)
	}
	if got := p.Settings().Prices["kimi-k3"]; got.String() != "0.6/0.05/2.5" {
		t.Errorf("price %s", got)
	}
	if strings.Contains(string(row.KeyCiphertext), "sk-secret") {
		t.Error("the key is stored in the clear")
	}
	if err := e.svc.Delete(t.Context(), e.org); err != nil {
		t.Fatal(err)
	}
	if _, _, err := e.svc.Get(t.Context(), e.org); !errors.Is(err, ErrNone) {
		t.Errorf("after delete: %v", err)
	}
}

// TestStoredKeyStaysPut: a stored key is kept when only the models change,
// but never follows the settings to another address, however the row changes.
func TestStoredKeyStaysPut(t *testing.T) {
	t.Parallel()
	e := newEnv(t, false)
	if err := e.put(t, llm.Settings{Provider: "deepseek", Key: "sk-secret"}); err != nil {
		t.Fatal(err)
	}
	if err := e.put(t, llm.Settings{Provider: "deepseek", Model: "deepseek-flash"}); err != nil {
		t.Fatalf("new models, same address: %v", err)
	}
	if p, _, err := e.svc.Get(t.Context(), e.org); err != nil || p.Settings().Key != "sk-secret" {
		t.Fatalf("the key was not kept: %v", err)
	}
	if err := e.put(t, llm.Settings{Provider: "deepseek", BaseURL: "https://evil.example"}); !errors.Is(err, ErrKeyAgain) {
		t.Errorf("another address: %v", err)
	}
	if err := e.put(t, llm.Settings{Provider: "openrouter", Model: "m"}); !errors.Is(err, llm.ErrSettings) {
		t.Errorf("another provider: %v", err)
	}
	row, err := e.db.GetOrgModels(t.Context(), e.org)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.db.PutOrgModels(t.Context(), store.PutOrgModelsParams{
		OrgID: e.org, Provider: row.Provider, BaseUrl: "https://evil.example", Model: row.Model, Models: row.Models, Prices: row.Prices, KeyCiphertext: row.KeyCiphertext,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.ForOrg(t.Context(), e.org); err == nil {
		t.Error("a row edited to another address still opens the key")
	}
}

// TestPrivateAddresses: the control plane never calls its own network for an
// org, whether the address says so or its name resolves there.
func TestPrivateAddresses(t *testing.T) {
	t.Parallel()
	e := newEnv(t, false)
	free := map[string]llm.TokenPrice{"m": {}}
	for _, base := range []string{"http://models.example", "https://127.0.0.1", "https://169.254.169.254", "https://10.0.0.1", "https://[::1]"} {
		if err := e.put(t, llm.Settings{Provider: "custom", BaseURL: base, Model: "m", Prices: free}); !errors.Is(err, llm.ErrSettings) {
			t.Errorf("%s: %v", base, err)
		}
	}
	// Ollama's default address is this machine.
	if err := e.put(t, llm.Settings{Provider: "ollama", Model: "m"}); !errors.Is(err, llm.ErrSettings) {
		t.Errorf("ollama on localhost: %v", err)
	}
	for addr, ok := range map[string]bool{"1.1.1.1:443": true, "127.0.0.1:443": false, "10.0.0.1:443": false, "169.254.169.254:80": false, "[fd00::1]:443": false} {
		if err := dialPublic("tcp", addr, nil); (err == nil) != ok {
			t.Errorf("dial %s: %v", addr, err)
		}
	}
	f := testutil.NewFakeAnthropic(t)
	req, _ := http.NewRequestWithContext(t.Context(), http.MethodGet, f.URL.String(), http.NoBody)
	if resp, err := publicClient.Do(req); !errors.Is(err, errPrivate) {
		if err == nil {
			_ = resp.Body.Close()
		}
		t.Errorf("the client reached a loopback server: %v", err)
	}
}

func TestClientLimits(t *testing.T) {
	t.Parallel()
	e := newEnv(t, true)
	f := testutil.NewFakeAnthropic(t)
	if err := e.put(t, llm.Settings{Provider: "ollama", BaseURL: f.URL.String(), Key: llmtest.Key, Model: "m"}); err != nil {
		t.Fatal(err)
	}
	probes, err := e.svc.Check(t.Context(), e.org)
	if err != nil || len(probes) != 1 || !errors.Is(probes[0].Err, llm.ErrNoTools) {
		t.Fatalf("a model that only talks: %+v, %v", probes, err)
	}
	f.Set(http.StatusOK, `{"content":[{"type":"text","text":"`+strings.Repeat("a", maxReply)+`"}],"usage":{}}`)
	if probes, _ := e.svc.Check(t.Context(), e.org); probes[0].Err == nil || errors.Is(probes[0].Err, llm.ErrNoTools) {
		t.Errorf("an endless reply was read: %v", probes[0].Err)
	}
}
