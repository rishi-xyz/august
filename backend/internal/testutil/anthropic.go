package testutil

import (
	"testing"

	"github.com/shopspring/decimal"

	"github.com/august-dev/august/backend/internal/config"

	"github.com/august-dev/august/runner/llm/llmtest"
)

// FakeAnthropicKey is the provider key FakeAnthropic accepts.
const FakeAnthropicKey = llmtest.Key

// FakeAnthropic is Anthropic's Messages API (runner/llm/llmtest, shared
// with the runner's own gateway tests).
type FakeAnthropic struct{ *llmtest.Fake }

// AnthropicReply is a finished message with text as its only text block,
// after a thinking block. Its usage costs 0.0072 USD on claude-sonnet-5-5.
func AnthropicReply(text string) string { return llmtest.Reply(text) }

// NewFakeAnthropic starts a FakeAnthropic answering AnthropicReply("ok").
func NewFakeAnthropic(t testing.TB) *FakeAnthropic { return &FakeAnthropic{llmtest.New(t)} }

// LLM is gateway configuration that calls f and lets a run spend budget USD.
func (f *FakeAnthropic) LLM(budget string) config.LLM {
	return config.LLM{AnthropicAPIKey: FakeAnthropicKey, AnthropicBaseURL: f.URL, RunBudgetUSD: decimal.RequireFromString(budget)}
}
