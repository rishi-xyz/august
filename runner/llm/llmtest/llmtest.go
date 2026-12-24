// Package llmtest is a fake of Anthropic's Messages API for the tests of
// every LLM gateway: the control plane's (backend) and the self-hosted
// runner's (runner/llm).
package llmtest

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync"
	"testing"

	"github.com/august-dev/august/runner/llm"
)

// Key is the provider key Fake accepts.
const Key = "sk-ant-test"

// Fake is Anthropic's Messages API: it checks the key (the Go SDK sends API
// keys as a bearer token), keeps the bodies it gets, and answers with the
// status and reply last set.
type Fake struct {
	URL    *url.URL
	mu     sync.Mutex
	bodies []string
	status int
	reply  string
}

// Reply is a finished message with text as its only text block, after a
// thinking block. Its usage costs 0.0072 USD on claude-sonnet-5-5.
func Reply(text string) string {
	t, _ := json.Marshal(text)
	return `{"id":"msg_1","type":"message","role":"assistant","model":"claude-sonnet-5-5",` +
		`"content":[{"type":"thinking","thinking":"","signature":"sig"},{"type":"text","text":` + string(t) + `}],"stop_reason":"end_turn",` +
		`"usage":{"input_tokens":1000,"output_tokens":500,"cache_creation_input_tokens":0,"cache_read_input_tokens":2000}}`
}

// New starts a Fake answering Reply("ok"), stopped with the test.
func New(t testing.TB) *Fake {
	t.Helper()
	f := &Fake{status: http.StatusOK, reply: Reply("ok")}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/v1/messages" || r.Header.Get("Authorization") != "Bearer "+Key {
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

// Provider is a provider with settings s whose address is f and whose key,
// unless s has one, is the one f accepts.
func (f *Fake) Provider(t testing.TB, s llm.Settings) *llm.Provider {
	t.Helper()
	s.BaseURL = f.URL.String()
	if s.Key == "" {
		s.Key = Key
	}
	p, err := llm.NewProvider(s)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// Set makes later calls answer status with reply.
func (f *Fake) Set(status int, reply string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.status, f.reply = status, reply
}

// Calls returns the request bodies received so far.
func (f *Fake) Calls() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.bodies...)
}
