package llm_test

import (
	"errors"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/shopspring/decimal"

	"github.com/august-dev/august/runner/llm"
	"github.com/august-dev/august/runner/llm/llmtest"
)

// env is a getenv over m.
func env(m map[string]string) func(string) string {
	return func(name string) string { return m[name] }
}

func TestFromEnv(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		env          map[string]string
		url          string
		judge        string
		triage       string
		noStructured bool
	}{
		"only a key is Claude": {
			map[string]string{llm.EnvKey: " sk "}, "https://api.anthropic.com", "claude-haiku-5-5", "claude-opus-5-5", false,
		},
		"deepseek has defaults": {
			map[string]string{llm.EnvProvider: "deepseek", llm.EnvKey: "sk"}, "https://api.deepseek.com/anthropic", "deepseek-flash", "deepseek-v4-pro", true,
		},
		"ollama needs no key or price": {
			map[string]string{llm.EnvProvider: "ollama", llm.EnvModel: "qwen3:4b"}, "http://localhost:11434", "qwen3:4b", "qwen3:4b", true,
		},
		"openrouter reports its cost": {
			map[string]string{llm.EnvProvider: "openrouter", llm.EnvKey: "sk", llm.EnvModel: "z-ai/glm-5.3:free", llm.EnvModels: "triage=a/b"},
			"https://openrouter.ai/api", "z-ai/glm-5.3:free", "a/b", true,
		},
		"custom, with the /v1 most docs show": {
			map[string]string{llm.EnvProvider: "custom", llm.EnvBaseURL: "http://gpu:8000/v1/", llm.EnvModel: "m", llm.EnvPrices: "m=0/0"},
			"http://gpu:8000", "m", "m", true,
		},
	} {
		p, err := llm.FromEnv(env(tc.env))
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		if p.BaseURL.String() != tc.url || p.Models["judge"] != tc.judge || p.Models["triage"] != tc.triage || p.Structured == tc.noStructured {
			t.Errorf("%s: %s %v structured=%v", name, p.BaseURL, p.Models, p.Structured)
		}
		// The run's gateway container gets the same provider.
		again, err := llm.FromEnv(env(p.Settings().Env()))
		if err != nil || again.BaseURL.String() != tc.url || !maps.Equal(again.Models, p.Models) {
			t.Errorf("%s: read back as %+v (%v)", name, again, err)
		}
	}
	if p, err := llm.FromEnv(env(nil)); p != nil || err != nil {
		t.Errorf("nothing set: %v, %v", p, err)
	}
}

func TestFromEnvRefuses(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		env  map[string]string
		want string
	}{
		"unknown provider":   {map[string]string{llm.EnvProvider: "gpt", llm.EnvKey: "sk-secret"}, "deepseek"},
		"no key":             {map[string]string{llm.EnvProvider: "deepseek"}, "API key"},
		"model without key":  {map[string]string{llm.EnvModel: "claude-haiku-5-5"}, "API key"},
		"no model":           {map[string]string{llm.EnvProvider: "ollama"}, "name the"},
		"no price":           {map[string]string{llm.EnvProvider: "kimi", llm.EnvKey: "sk-secret", llm.EnvModel: "kimi-k3"}, "kimi-k3"},
		"custom, no url":     {map[string]string{llm.EnvProvider: "custom", llm.EnvModel: "m", llm.EnvPrices: "m=0/0"}, "base URL"},
		"url with a key":     {map[string]string{llm.EnvKey: "sk-secret", llm.EnvBaseURL: "https://u:sk-secret@x.example"}, "base URL"},
		"not http":           {map[string]string{llm.EnvKey: "sk-secret", llm.EnvBaseURL: "ftp://x.example"}, "base URL"},
		"unknown purpose":    {map[string]string{llm.EnvKey: "sk-secret", llm.EnvModels: "think=m"}, "purpose"},
		"bad pair":           {map[string]string{llm.EnvKey: "sk-secret", llm.EnvModels: "triage"}, llm.EnvModels},
		"bad price":          {map[string]string{llm.EnvKey: "sk-secret", llm.EnvPrices: "m=1"}, llm.EnvPrices},
		"price not a number": {map[string]string{llm.EnvKey: "sk-secret", llm.EnvPrices: "m=a/b"}, llm.EnvPrices},
		"negative price":     {map[string]string{llm.EnvKey: "sk-secret", llm.EnvPrices: "m=-1/2"}, "must be 0 to"},
		"model with spaces":  {map[string]string{llm.EnvKey: "sk-secret", llm.EnvModel: "a b", llm.EnvPrices: "a b=1/2"}, "spaces"},
	} {
		_, err := llm.FromEnv(env(tc.env))
		if !errors.Is(err, llm.ErrSettings) || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: %v, want it to mention %q", name, err, tc.want)
		}
		if err != nil && strings.Contains(err.Error(), "sk-secret") {
			t.Errorf("%s: the error quotes the key: %v", name, err)
		}
	}
}

// TestForSandbox: a server on this machine is reached by the Docker host's
// name and named to the proxy; a public one needs neither.
func TestForSandbox(t *testing.T) {
	t.Parallel()
	for base, want := range map[string][2]string{
		"":                         {"http://host.docker.internal:11434", "host.docker.internal:11434"},
		"http://127.0.0.1:1234/x":  {"http://host.docker.internal:1234/x", "host.docker.internal:1234"},
		"http://gpu.lan":           {"http://gpu.lan:80", "gpu.lan:80"},
		"https://llm.example:8443": {"https://llm.example:8443", "llm.example:8443"},
		"https://ollama.com":       {"https://ollama.com", ""},
	} {
		p, err := llm.NewProvider(llm.Settings{Provider: llm.ProviderOllama, BaseURL: base, Model: "m"})
		if err != nil {
			t.Fatal(err)
		}
		in, private, err := p.ForSandbox()
		if err != nil || in.BaseURL.String() != want[0] || private != want[1] {
			t.Errorf("%q: %v, %q (%v), want %v", base, in.BaseURL, private, err, want)
		}
	}
}

// ask forwards one request for model to a fake answering reply.
func ask(t *testing.T, s llm.Settings, model, reply string) (llm.Call, error) {
	t.Helper()
	f := llmtest.New(t)
	f.Set(http.StatusOK, reply)
	p := f.Provider(t, s)
	req, err := p.Check([]byte(strings.Replace(request, "claude-sonnet-5-5", model, 1)))
	if err != nil {
		t.Fatal(err)
	}
	return llm.NewClient(p).Forward(t.Context(), req)
}

// TestCallCost: a call costs what the user's price says, else what
// OpenRouter reports, and is refused when nobody knows.
func TestCallCost(t *testing.T) {
	t.Parallel()
	withUsage := func(usage string) string { return `{"content":[],"usage":{` + usage + `}}` }
	read := decimal.RequireFromString("0.5")
	priced := map[string]llm.TokenPrice{"m": {Input: decimal.NewFromInt(1), Output: decimal.NewFromInt(2), CacheRead: &read}}
	million := withUsage(`"input_tokens":1000000,"output_tokens":1000000,"cache_read_input_tokens":1000000,"cost":99`)
	for name, tc := range map[string]struct {
		s     llm.Settings
		reply string
		want  string // "" means refused
	}{
		"the user's price":       {llm.Settings{Provider: "kimi", Model: "m", Prices: priced}, million, "3.5"},
		"local is free":          {llm.Settings{Provider: "ollama", Model: "m"}, million, "0"},
		"openrouter's report":    {llm.Settings{Provider: "openrouter", Model: "m"}, withUsage(`"input_tokens":5,"cost":0.0125`), "0.0125"},
		"openrouter, free model": {llm.Settings{Provider: "openrouter", Model: "m"}, withUsage(`"input_tokens":5,"cost":0`), "0"},
		"openrouter, own key": {
			llm.Settings{Provider: "openrouter", Model: "m"},
			withUsage(`"cost":0.01,"is_byok":true,"cost_details":{"upstream_inference_cost":0.2}`), "0.21",
		},
		"openrouter says nothing": {llm.Settings{Provider: "openrouter", Model: "m"}, withUsage(`"input_tokens":5`), ""},
		"a negative cost":         {llm.Settings{Provider: "openrouter", Model: "m"}, withUsage(`"cost":-1`), ""},
	} {
		call, err := ask(t, tc.s, "m", tc.reply)
		if tc.want == "" {
			if err == nil {
				t.Errorf("%s: cost %s, want a refusal", name, call.Cost)
			}
			continue
		}
		if err != nil || !call.Cost.Equal(decimal.RequireFromString(tc.want)) {
			t.Errorf("%s: %s (%v), want %s", name, call.Cost, err, tc.want)
		}
	}
}

// TestCheckOffersOnlyConfiguredModels: a gateway forwards to the provider's
// chosen models, not to any other the key could pay for.
func TestCheckOffersOnlyConfiguredModels(t *testing.T) {
	t.Parallel()
	p, err := llm.NewProvider(llm.Settings{Provider: "deepseek", Key: "k", Model: "deepseek-flash"})
	if err != nil {
		t.Fatal(err)
	}
	for _, model := range []string{"claude-sonnet-5-5", "deepseek-v4-pro", ""} {
		if _, err := p.Check([]byte(strings.Replace(request, "claude-sonnet-5-5", model, 1))); !errors.Is(err, llm.ErrInvalid) {
			t.Errorf("%q: %v", model, err)
		}
	}
}

// TestCheckTurnsThinkingOff checks that a local model answers without
// thinking first, unless asked to, and that no other provider's request is
// touched.
func TestCheckTurnsThinkingOff(t *testing.T) {
	t.Parallel()
	const plain, thinks = `{"model":"m","max_tokens":9}`, `{"model":"m","max_tokens":9,"thinking":{"type":"enabled","budget_tokens":5}}`
	for _, tc := range []struct{ provider, body, want string }{
		{llm.ProviderOllama, plain, `{"max_tokens":9,"model":"m","thinking":{"type":"disabled"}}`},
		{llm.ProviderOllama, thinks, thinks},
		{llm.ProviderCustom, plain, plain},
	} {
		var sent string
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			b, _ := io.ReadAll(r.Body)
			sent = string(b)
			w.WriteHeader(http.StatusBadRequest)
		}))
		p, err := llm.NewProvider(llm.Settings{Provider: tc.provider, BaseURL: srv.URL, Model: "m", Prices: map[string]llm.TokenPrice{"m": {}}})
		if err != nil {
			t.Fatal(err)
		}
		req, err := p.Check([]byte(tc.body))
		if err != nil {
			t.Fatal(err)
		}
		_, _ = llm.NewClient(p).Forward(t.Context(), req)
		srv.Close()
		if sent != tc.want {
			t.Errorf("%s forwards %s; want %s", tc.provider, sent, tc.want)
		}
	}
}

func TestProbeModels(t *testing.T) {
	t.Parallel()
	f := llmtest.New(t)
	c := llm.NewClient(f.Provider(t, llm.Settings{Provider: "ollama", Model: "small", Models: map[string]string{"triage": "big"}}))
	const click = `{"content":[{"type":"tool_use","id":"1","name":"click","input":{"role":"button","name":"Sign in"}}],"usage":{}}`
	f.Set(http.StatusOK, click)
	got := c.ProbeModels(t.Context())
	if len(got) != 2 || !slices.ContainsFunc(got, func(p llm.Probe) bool { return p.Model == "big" }) || got[0].Err != nil || got[1].Err != nil {
		t.Fatalf("two working models: %+v", got)
	}
	f.Set(http.StatusOK, llmtest.Reply("I would click Sign in."))
	if got := c.ProbeModels(t.Context()); !errors.Is(got[0].Err, llm.ErrNoTools) {
		t.Errorf("a model that only talks: %v", got[0].Err)
	}
	f.Set(http.StatusNotFound, `{"type":"error","error":{"type":"not_found_error","message":"model not found"}}`)
	if _, ok := errors.AsType[*llm.Upstream](c.ProbeModels(t.Context())[0].Err); !ok {
		t.Error("an unknown model is the provider's answer")
	}
}
