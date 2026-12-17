package testutil

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync"
	"testing"

	"github.com/shopspring/decimal"

	"github.com/august-dev/august/backend/internal/config"
)

// FakeAnthropicKey is the provider key FakeAnthropic accepts.
const FakeAnthropicKey = "sk-ant-test"

// FakeAnthropic is Anthropic's Messages API: it checks the key (the Go SDK
// sends API keys as a bearer token), keeps the bodies it gets, and answers
// with the status and reply last set.
type FakeAnthropic struct {
	URL    *url.URL
	mu     sync.Mutex
	bodies []string
	status int
	reply  string
}

// AnthropicReply is a finished message with text as its only text block,
// after a thinking block. Its usage costs 0.0072 USD on claude-sonnet-5-5.
func AnthropicReply(text string) string {
	t, _ := json.Marshal(text)
	return `{"id":"msg_1","type":"message","role":"assistant","model":"claude-sonnet-5-5",` +
		`"content":[{"type":"thinking","thinking":"","signature":"sig"},{"type":"text","text":` + string(t) + `}],"stop_reason":"end_turn",` +
		`"usage":{"input_tokens":1000,"output_tokens":500,"cache_creation_input_tokens":0,"cache_read_input_tokens":2000}}`
}

// NewFakeAnthropic starts a FakeAnthropic answering AnthropicReply("ok").
func NewFakeAnthropic(t testing.TB) *FakeAnthropic {
	t.Helper()
	f := &FakeAnthropic{status: http.StatusOK, reply: AnthropicReply("ok")}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/v1/messages" || r.Header.Get("Authorization") != "Bearer "+FakeAnthropicKey {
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

// Set makes later calls answer status with reply.
func (f *FakeAnthropic) Set(status int, reply string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.status, f.reply = status, reply
}

// Calls returns the request bodies received so far.
func (f *FakeAnthropic) Calls() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.bodies...)
}

// LLM is gateway configuration that calls f and lets a run spend budget USD.
func (f *FakeAnthropic) LLM(budget string) config.LLM {
	return config.LLM{AnthropicAPIKey: FakeAnthropicKey, AnthropicBaseURL: f.URL, RunBudgetUSD: decimal.RequireFromString(budget)}
}
