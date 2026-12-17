package llm

import (
	"testing"

	"github.com/shopspring/decimal"

	"github.com/august-dev/august/runner/apitest"
)

func TestCost(t *testing.T) {
	t.Parallel()
	type breakdown = struct {
		Ephemeral5m int64 `json:"ephemeral_5m_input_tokens"`
		Ephemeral1h int64 `json:"ephemeral_1h_input_tokens"`
	}
	for name, tc := range map[string]struct {
		model string
		u     Usage
		want  string
	}{
		// 1000×$2 + 2000×$0.10 + 500×$10, per million.
		"sonnet with cache reads": {"claude-sonnet-5-5", Usage{InputTokens: 1000, CacheReadInputTokens: 2000, OutputTokens: 500}, "0.0072"},
		// Writes without a breakdown are 5-minute writes: 4000×$5 + 100×$20.
		"opus cache write": {"claude-opus-5-5", Usage{CacheCreationInputTokens: 4000, OutputTokens: 100}, "0.022"},
		// 1000×$5 (5m) + 1000×$8 (1h).
		"opus write breakdown": {"claude-opus-5-5", Usage{CacheCreationInputTokens: 2000, CacheCreation: &breakdown{1000, 1000}}, "0.013"},
		// 100,000 tokens is not over the threshold: 100000×$0.10 + 1000×$0.50.
		"haiku at the threshold": {"claude-haiku-5-5", Usage{InputTokens: 100_000, OutputTokens: 1000}, "0.0105"},
		// Over it, every token is priced higher, cached ones included:
		// 50000×$0.50 + 50001×$0.05 + 1000×$2.50.
		"haiku long prompt": {"claude-haiku-5-5", Usage{InputTokens: 50_000, CacheReadInputTokens: 50_001, OutputTokens: 1000}, "0.03000005"},
	} {
		got := Models[tc.model].Cost(tc.u)
		if want := decimal.RequireFromString(tc.want).Round(6); !got.Equal(want) {
			t.Errorf("%s: %s, want %s", name, got, want)
		}
	}
}

func TestPurposeModels(t *testing.T) {
	t.Parallel()
	purposes := apitest.Enum(t, "LLMPurpose")
	if len(PurposeModels) != len(purposes) {
		t.Errorf("PurposeModels covers %d purposes, the contract has %v", len(PurposeModels), purposes)
	}
	for _, p := range purposes {
		if _, ok := Models[PurposeModels[p]]; !ok {
			t.Errorf("purpose %s uses %q, which the gateway does not offer", p, PurposeModels[p])
		}
	}
}
