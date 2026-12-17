package api

import (
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/shopspring/decimal"

	"github.com/august-dev/august/backend/internal/config"
	"github.com/august-dev/august/backend/internal/store"

	"github.com/august-dev/august/runner/apitest"
)

// fakeAnthropic is the Messages API: it checks the gateway's key (the Go
// SDK sends API keys as a bearer token), keeps the
// bodies it gets, and answers with status and reply.
type fakeAnthropic struct {
	URL    *url.URL
	mu     sync.Mutex
	bodies []string
	status int
	reply  string
}

const fakeKey = "sk-ant-test"

// fakeReply is a message whose usage costs 0.0072 USD on claude-sonnet-5-5.
const fakeReply = `{"id":"msg_1","type":"message","role":"assistant","model":"claude-sonnet-5-5",` +
	`"content":[{"type":"text","text":"click #checkout"}],"stop_reason":"end_turn",` +
	`"usage":{"input_tokens":1000,"output_tokens":500,"cache_creation_input_tokens":0,"cache_read_input_tokens":2000}}`

func newFakeAnthropic(t *testing.T) *fakeAnthropic {
	t.Helper()
	f := &fakeAnthropic{status: http.StatusOK, reply: fakeReply}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/v1/messages" || r.Header.Get("Authorization") != "Bearer "+fakeKey {
			http.Error(w, `{"type":"error","error":{"type":"authentication_error","message":"bad key"}}`, http.StatusUnauthorized)
			return
		}
		b, _ := io.ReadAll(r.Body)
		f.mu.Lock()
		f.bodies = append(f.bodies, string(b))
		status, reply := f.status, f.reply
		f.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = io.WriteString(w, reply)
	}))
	t.Cleanup(srv.Close)
	f.URL, _ = url.Parse(srv.URL)
	return f
}

func (f *fakeAnthropic) set(status int, reply string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.status, f.reply = status, reply
}

func (f *fakeAnthropic) calls() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.bodies...)
}

// message is a Messages request; extra is spliced in before the messages.
func message(model, extra string) string {
	return `{"model":"` + model + `","max_tokens":1024,` + extra + `"messages":[{"role":"user","content":"next step?"}]}`
}

// newLLMEnv is a runner env whose gateway calls a fake Anthropic and lets a
// run spend budget USD; ask sends a Messages request as run a's agent.
func newLLMEnv(t *testing.T, budget string) (*fakeAnthropic, runnerEnv, func(body, purpose string) *httptest.ResponseRecorder) {
	t.Helper()
	f := newFakeAnthropic(t)
	e := newRunnerEnv(t, func(o *Options) {
		o.LLM = config.LLM{AnthropicAPIKey: fakeKey, AnthropicBaseURL: f.URL, RunBudgetUSD: decimal.RequireFromString(budget)}
	})
	return f, e, func(body, purpose string) *httptest.ResponseRecorder {
		return e.callWith(t, e.tokA, e.a, "POST", "/llm/v1/messages", body, map[string]string{PurposeHeader: purpose})
	}
}

func TestLLMGateway(t *testing.T) {
	t.Parallel()
	f, e, ask := newLLMEnv(t, "0.01")

	body := message("claude-sonnet-5-5", `"system":"You test web apps.",`)
	rec := ask(body, "explore")
	if rec.Code != http.StatusOK || rec.Body.String() != fakeReply {
		t.Fatalf("call: %d %s", rec.Code, rec.Body)
	}
	if got := f.calls(); len(got) != 1 || got[0] != body {
		t.Fatalf("the provider must get the request byte for byte: %q", got)
	}
	calls, err := e.db.ListLLMCalls(t.Context(), store.ListLLMCallsParams{OrgID: e.a.OrgID, RunID: e.a.ID})
	if err != nil || len(calls) != 1 || calls[0].Purpose != store.LlmPurposeExplore || calls[0].Model != "claude-sonnet-5-5" ||
		calls[0].InputTokens != 1000 || calls[0].CacheReadTokens != 2000 || !calls[0].CostUsd.Equal(decimal.RequireFromString("0.0072")) {
		t.Fatalf("logged %+v (%v)", calls, err)
	}
	tool := message("claude-sonnet-5-5", `"tools":[{"name":"click","input_schema":{"type":"object"}}],`)
	if rec := ask(tool, "heal"); rec.Code != http.StatusOK {
		t.Errorf("the agent's own tool: %d %s", rec.Code, rec.Body)
	}
	// Spent 0.0144 of 0.01: the next call is refused before the provider.
	if rec := ask(body, "explore"); rec.Code != http.StatusForbidden || len(f.calls()) != 2 {
		t.Errorf("over budget: %d %s", rec.Code, rec.Body)
	}
}

func TestLLMGatewayRefuses(t *testing.T) {
	t.Parallel()
	f, _, ask := newLLMEnv(t, "5")
	body := message("claude-sonnet-5-5", "")
	for name, tc := range map[string]struct{ body, purpose string }{
		"no purpose":    {body, ""},
		"unknown model": {message("gpt-5", ""), "explore"},
		"streaming":     {message("claude-sonnet-5-5", `"stream":true,`), "explore"},
		"huge max":      {strings.Replace(body, `"max_tokens":1024`, `"max_tokens":64000`, 1), "explore"},
		"web search":    {message("claude-sonnet-5-5", `"tools":[{"type":"web_search_20260318","name":"web_search"}],`), "explore"},
		"mcp server":    {message("claude-sonnet-5-5", `"mcp_servers":[{"type":"url","url":"https://x.example","name":"x"}],`), "explore"},
		"not a request": {`[1,2]`, "judge"},
	} {
		if rec := ask(tc.body, tc.purpose); rec.Code != http.StatusBadRequest {
			t.Errorf("%s: %d %s", name, rec.Code, rec.Body)
		}
	}
	if n := len(f.calls()); n != 0 {
		t.Errorf("refused requests reached the provider: %d calls", n)
	}
}

func TestLLMGatewayUpstream(t *testing.T) {
	t.Parallel()
	f, e, send := newLLMEnv(t, "5")
	ask := func() *httptest.ResponseRecorder { return send(message("claude-opus-5-5", ""), "triage") }
	bad := `{"type":"error","error":{"type":"invalid_request_error","message":"messages: empty"}}`
	f.set(http.StatusBadRequest, bad)
	if rec := ask(); rec.Code != http.StatusBadRequest || rec.Body.String() != bad {
		t.Errorf("a provider 400 passes through: %d %s", rec.Code, rec.Body)
	}
	f.set(http.StatusUnauthorized, `{"type":"error","error":{"type":"authentication_error","message":"invalid x-api-key"}}`)
	if rec := ask(); rec.Code != http.StatusBadGateway {
		t.Errorf("the gateway's bad key is not the agent's 401: %d", rec.Code)
	}
	if rec := e.callWith(t, e.tokB, e.a, "POST", "/llm/v1/messages", message("claude-opus-5-5", ""), map[string]string{PurposeHeader: "triage"}); rec.Code != http.StatusNotFound {
		t.Errorf("another run's token: %d", rec.Code)
	}

	off := newRunnerEnv(t)
	if rec := off.callWith(t, off.tokA, off.a, "POST", "/llm/v1/messages", message("claude-opus-5-5", ""), map[string]string{PurposeHeader: "triage"}); rec.Code != http.StatusServiceUnavailable {
		t.Errorf("without a key: %d", rec.Code)
	}
}

// TestLLMRouteMatchesContract keeps the plain handler's path and header in
// step with operation llmMessages, which the generated server leaves out.
func TestLLMRouteMatchesContract(t *testing.T) {
	t.Parallel()
	id, params := apitest.Operation(t, "post", llmPath)
	want := apitest.Param{Name: PurposeHeader, In: "header", Required: true}
	want.Schema.Ref = "#/components/schemas/LLMPurpose"
	if id != "llmMessages" || !slices.Contains(params, want) {
		t.Errorf("POST %s is %q with %+v; want llmMessages requiring header %s of type LLMPurpose", llmPath, id, params, PurposeHeader)
	}
}
