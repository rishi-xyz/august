package llm_test

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/shopspring/decimal"

	"github.com/august-dev/august/runner/llm"
	"github.com/august-dev/august/runner/llm/llmtest"
)

const request = `{"model":"claude-sonnet-5-5","max_tokens":100,"messages":[{"role":"user","content":"hi"}]}`

// post sends body to the gateway with bearer and returns the status and body.
func post(t *testing.T, url, bearer, body string) (int, string) {
	t.Helper()
	req, _ := http.NewRequestWithContext(t.Context(), http.MethodPost, url+"/v1/runner/runs/r1/llm/v1/messages", strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+bearer)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	b, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(b)
}

func newGateway(t *testing.T, key, budget string) (*llm.Gateway, *llmtest.Fake, string) {
	t.Helper()
	f := llmtest.New(t)
	g := llm.NewGateway(llm.NewClient(f.Provider(t, llm.Settings{Key: key})), "agent-token", decimal.RequireFromString(budget), slog.New(slog.DiscardHandler))
	srv := httptest.NewServer(g.Handler())
	t.Cleanup(srv.Close)
	return g, f, srv.URL
}

// TestGateway: a self-hosted run's gateway forwards checked requests with
// the customer's key, adds their cost and stops at the budget.
func TestGateway(t *testing.T) {
	t.Parallel()
	g, f, url := newGateway(t, llmtest.Key, "0.01")
	if status, body := post(t, url, "agent-token", request); status != http.StatusOK || !strings.Contains(body, `"msg_1"`) {
		t.Fatalf("first call: %d %s", status, body)
	}
	if !g.Spent().Equal(decimal.RequireFromString("0.0072")) || len(f.Calls()) != 1 {
		t.Fatalf("spent %s after %d calls", g.Spent(), len(f.Calls()))
	}
	// 0.0072 < 0.01: one more call is allowed; then the budget is spent.
	if status, _ := post(t, url, "agent-token", request); status != http.StatusOK {
		t.Fatalf("second call: %d", status)
	}
	if status, body := post(t, url, "agent-token", request); status != http.StatusForbidden || !strings.Contains(body, "budget") {
		t.Fatalf("over budget: %d %s", status, body)
	}
	if len(f.Calls()) != 2 {
		t.Errorf("the provider got %d calls, want 2", len(f.Calls()))
	}
}

// TestGatewayRefusals: a wrong token, a request the policy refuses, and a
// key the provider refuses never reach the agent as a provider answer.
func TestGatewayRefusals(t *testing.T) {
	t.Parallel()
	_, f, url := newGateway(t, llmtest.Key, "5")
	if status, _ := post(t, url, "wrong", request); status != http.StatusUnauthorized {
		t.Errorf("wrong token: %d", status)
	}
	streaming := strings.Replace(request, `"max_tokens"`, `"stream":true,"max_tokens"`, 1)
	if status, _ := post(t, url, "agent-token", streaming); status != http.StatusBadRequest {
		t.Errorf("streaming: %d", status)
	}
	if len(f.Calls()) != 0 {
		t.Fatalf("refused requests reached the provider: %q", f.Calls())
	}
	f.Set(http.StatusTooManyRequests, `{"type":"error","error":{"type":"rate_limit_error","message":"slow down"}}`)
	if status, body := post(t, url, "agent-token", request); status != http.StatusTooManyRequests || !strings.Contains(body, "slow down") {
		t.Errorf("provider refusal: %d %s", status, body)
	}

	_, _, badKey := newGateway(t, "sk-wrong", "5")
	if status, body := post(t, badKey, "agent-token", request); status != http.StatusBadGateway || !strings.Contains(body, llm.EnvKey) {
		t.Errorf("wrong key: %d %s", status, body)
	}
}
