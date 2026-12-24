package api

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/shopspring/decimal"

	"github.com/august-dev/august/backend/internal/store"
	"github.com/august-dev/august/backend/internal/testutil"

	"github.com/august-dev/august/runner/llm/llmtest"
)

const modelsPath = "/v1/orgs/acme/models"

// modelsEnv is an org beside two fake providers: its own, and August's
// default.
type modelsEnv struct {
	runnerEnv
	own, def *testutil.FakeAnthropic
}

func newModelsEnv(t *testing.T) modelsEnv {
	t.Helper()
	m := modelsEnv{own: testutil.NewFakeAnthropic(t), def: testutil.NewFakeAnthropic(t)}
	m.runnerEnv = newRunnerEnv(t, func(o *Options) { o.LLM = m.def.LLM(t, "5"); o.LLM.AllowPrivate = true })
	return m
}

// choose makes the org use its own provider.
func (e modelsEnv) choose(t *testing.T) {
	t.Helper()
	body := `{"provider":"custom","base_url":"` + e.own.URL.String() + `","api_key":"` + llmtest.Key +
		`","model":"m","overrides":{"judge":"tiny"},"prices":{"m":{"input":"1","output":"2"},"tiny":{"input":"0","output":"0"}}}`
	if got := e.as(t, e.owner, req{method: "PUT", path: modelsPath, body: body}); got != http.StatusOK {
		t.Fatalf("put: %d", got)
	}
}

// get returns the settings, and the response as text.
func (e modelsEnv) get(t *testing.T) (ModelSettings, string) {
	t.Helper()
	rec := e.do(t, req{method: "GET", path: modelsPath, session: e.owner.session})
	var m ModelSettings
	if err := json.Unmarshal(rec.Body.Bytes(), &m); err != nil {
		t.Fatalf("%d %s: %v", rec.Code, rec.Body, err)
	}
	return m, rec.Body.String()
}

// TestModelSettings: an org sees what it chose, but never a key, nor where
// August's default provider is.
func TestModelSettings(t *testing.T) {
	t.Parallel()
	e := newModelsEnv(t)
	if m, raw := e.get(t); m.Own || m.Provider == nil || m.Models["judge"] != "claude-haiku-5-5" || strings.Contains(raw, e.def.URL.Host) {
		t.Errorf("default: %s", raw)
	}
	if _, raw := e.get(t); strings.Contains(raw, "null") {
		t.Errorf("a missing map must be {}: %s", raw)
	}
	if got := e.as(t, e.owner, req{method: "POST", path: modelsPath + "/check"}); got != http.StatusConflict {
		t.Errorf("check without own models: %d", got)
	}
	e.choose(t)
	m, raw := e.get(t)
	if !m.Own || !m.HasKey || m.Models["judge"] != "tiny" || m.Models["explore"] != "m" || m.Prices["m"].Output != "2" {
		t.Errorf("own: %s", raw)
	}
	if strings.Contains(raw, llmtest.Key) {
		t.Error("the key came back")
	}
	if got := e.as(t, e.owner, req{method: "DELETE", path: modelsPath}); got != http.StatusNoContent {
		t.Errorf("delete: %d", got)
	}
	if m, _ := e.get(t); m.Own {
		t.Error("still the org's own after delete")
	}
}

func TestModelSettingsRefused(t *testing.T) {
	t.Parallel()
	e := newModelsEnv(t)
	e.choose(t)
	for name, c := range map[string]struct{ body, says string }{
		"no price":      {`{"provider":"kimi","api_key":"k","model":"m"}`, "price"},
		"bad price":     {`{"provider":"kimi","api_key":"k","model":"m","prices":{"m":{"input":"x","output":"1"}}}`, "amount in USD"},
		"key elsewhere": {`{"provider":"custom","base_url":"https://evil.example","model":"tiny","prices":{"tiny":{"input":"0","output":"0"}}}`, "API key again"},
	} {
		rec := e.do(t, req{method: "PUT", path: modelsPath, body: c.body, session: e.owner.session, csrf: e.owner.csrf})
		if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), c.says) {
			t.Errorf("%s: %d %s", name, rec.Code, rec.Body)
		}
	}
}

// TestModelsServeRuns: a run's agent is told the org's models, and its calls
// go to the org's provider at the org's prices.
func TestModelsServeRuns(t *testing.T) {
	t.Parallel()
	e := newModelsEnv(t)
	e.choose(t)
	if _, cfg := e.config(t, e.tokA, e.a); cfg.LlmModels.Explore != "m" || cfg.LlmModels.Judge != "tiny" {
		t.Errorf("the run's models = %+v", cfg.LlmModels)
	}
	ask := func(model string) int {
		return e.callWith(t, e.tokA, e.a, "POST", "/llm/v1/messages", message(model, ""), map[string]string{PurposeHeader: "explore"}).Code
	}
	if got := ask("m"); got != http.StatusOK || len(e.own.Calls()) != 1 || len(e.def.Calls()) != 0 {
		t.Errorf("call: %d; own got %d, the default %d", got, len(e.own.Calls()), len(e.def.Calls()))
	}
	if got := ask("claude-sonnet-5-5"); got != http.StatusBadRequest {
		t.Errorf("August's model on the org's provider: %d", got)
	}
	// 1000 in × $1 + 2000 cached × $1 + 500 out × $2, per million.
	calls, err := e.db.ListLLMCalls(t.Context(), store.ListLLMCallsParams{OrgID: e.a.OrgID, RunID: e.a.ID})
	if err != nil || len(calls) != 1 || !calls[0].CostUsd.Equal(decimal.RequireFromString("0.004")) {
		t.Errorf("logged %+v (%v)", calls, err)
	}
}

// TestCheckModels: the provider's own words say why a model does not work.
func TestCheckModels(t *testing.T) {
	t.Parallel()
	e := newModelsEnv(t)
	e.choose(t)
	e.own.Set(http.StatusNotFound, `{"type":"error","error":{"type":"not_found_error","message":"no such model"}}`)
	rec := e.do(t, req{method: "POST", path: modelsPath + "/check", session: e.owner.session, csrf: e.owner.csrf})
	var checks []ModelCheck
	if err := json.Unmarshal(rec.Body.Bytes(), &checks); err != nil || len(checks) != 2 {
		t.Fatalf("%d %s: %v", rec.Code, rec.Body, err)
	}
	for _, c := range checks {
		if c.Ok || c.Error == nil || !strings.Contains(*c.Error, "404: no such model") {
			t.Errorf("%+v", c)
		}
	}
}
