package gateway_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/august-dev/august/backend/internal/gateway"
	"github.com/august-dev/august/backend/internal/store"
	"github.com/august-dev/august/backend/internal/testutil"

	"github.com/august-dev/august/runner/llm"
)

// TestPromptBody: Claude enforces the schema itself; other providers get it
// in the prompt, and not in a field they ignore.
func TestPromptBody(t *testing.T) {
	t.Parallel()
	p := gateway.Prompt{Purpose: store.LlmPurposeTriage, System: "Be brief.", User: "why?", Schema: json.RawMessage(`{"type":"object"}`), MaxTokens: 100}
	for provider, structured := range map[string]bool{llm.ProviderAnthropic: true, llm.ProviderDeepSeek: false} {
		to, err := llm.NewProvider(llm.Settings{Provider: provider, Key: "k"})
		if err != nil {
			t.Fatal(err)
		}
		body, err := p.Body(to)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := to.Check(body); err != nil {
			t.Errorf("%s: its gateway refuses the prompt: %v", provider, err)
		}
		var got struct {
			Model        string          `json:"model"`
			System       string          `json:"system"`
			OutputConfig json.RawMessage `json:"output_config"`
		}
		if err := json.Unmarshal(body, &got); err != nil {
			t.Fatal(err)
		}
		inPrompt := strings.Contains(got.System, `{"type":"object"}`)
		if got.Model != to.Models["triage"] || (got.OutputConfig != nil) != structured || inPrompt == structured {
			t.Errorf("%s: %s", provider, body)
		}
	}
}

func TestDecodeReplyFence(t *testing.T) {
	t.Parallel()
	for text, ok := range map[string]bool{
		`{"a":1}`:                           true,
		"```json\n{\"a\":1}\n```":           true,
		"```\n{\"a\":1}\n```\n":             true,
		"Here you go:\n```\n{\"a\":1}\n```": false,
		"```json\n{\"a\":1}":                false,
		"```yaml\na: 1\n```":                false,
	} {
		var out struct{ A int }
		if err := gateway.DecodeReply([]byte(testutil.AnthropicReply(text)), &out); (err == nil) != ok || (ok && out.A != 1) {
			t.Errorf("%q: %+v, %v", text, out, err)
		}
	}
}
