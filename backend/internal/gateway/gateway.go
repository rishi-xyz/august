// Package gateway is the control plane's LLM gateway (checklist 4.1,
// .docs/03-architecture/test-agent.md#llm-gateway): a cloud run's agent
// calls Claude through it, never with a provider key of its own. On top of
// runner/llm's model list and request policy it refuses a run whose budget
// is spent and logs every call's tokens and cost in llm_calls.
package gateway

import (
	"context"
	"errors"
	"fmt"

	"github.com/shopspring/decimal"

	"github.com/august-dev/august/backend/internal/config"
	"github.com/august-dev/august/backend/internal/store"

	"github.com/august-dev/august/runner/llm"
)

// Errors, besides llm.ErrInvalid and *llm.Upstream.
var (
	// ErrDisabled means no provider key is configured.
	ErrDisabled = errors.New("the LLM gateway is not configured")
	// ErrBudget means the run has spent its budget.
	ErrBudget = errors.New("the run's LLM budget is spent")
	// ErrSelfHosted refuses a self-hosted run: it calls the model with the
	// customer's own key, never August's.
	ErrSelfHosted = errors.New("a self-hosted run uses its own LLM key, not the gateway")
)

// Service forwards cloud runs' model calls.
type Service struct {
	store  *store.Store
	client *llm.Client // nil when disabled
	budget decimal.Decimal
}

// New returns a Service; without an API key every call fails with ErrDisabled.
func New(s *store.Store, c config.LLM) *Service {
	g := &Service{store: s, budget: c.RunBudgetUSD}
	if c.AnthropicAPIKey != "" {
		g.client = llm.NewClient(c.AnthropicAPIKey, c.AnthropicBaseURL)
	}
	return g
}

// Call forwards one Messages request for run and returns the provider's
// reply. The run's spending is checked before the call, so concurrent
// calls can each overshoot the budget by at most their own cost.
func (g *Service) Call(ctx context.Context, run store.Run, purpose store.LlmPurpose, body []byte) ([]byte, error) {
	if run.Mode != store.RunModeCloud {
		return nil, ErrSelfHosted
	}
	if g.client == nil {
		return nil, ErrDisabled
	}
	if !purpose.Valid() {
		return nil, fmt.Errorf("%w: unknown purpose %q", llm.ErrInvalid, purpose)
	}
	req, err := llm.Check(body)
	if err != nil {
		return nil, err
	}
	spent, err := g.store.GetRunCost(ctx, store.GetRunCostParams{OrgID: run.OrgID, ID: run.ID})
	if err != nil {
		return nil, fmt.Errorf("load the run's spending: %w", err)
	}
	if spent.GreaterThanOrEqual(g.budget) {
		return nil, fmt.Errorf("%w: %s of %s USD", ErrBudget, spent.StringFixed(2), g.budget.StringFixed(2))
	}
	call, err := g.client.Forward(ctx, req)
	if err != nil {
		return nil, err
	}
	u := call.Usage
	_, err = g.store.RecordLLMCall(ctx, store.RecordLLMCallParams{
		OrgID: run.OrgID, RunID: run.ID, Purpose: purpose, Model: req.Model,
		InputTokens: u.InputTokens, OutputTokens: u.OutputTokens,
		CacheWriteTokens: u.CacheCreationInputTokens, CacheReadTokens: u.CacheReadInputTokens,
		CostUsd: call.Cost, LatencyMs: int32(min(call.Latency.Milliseconds(), 1<<31-1)), //nolint:gosec // bounded above
	})
	if err != nil {
		return nil, fmt.Errorf("record the call: %w", err)
	}
	return call.Reply, nil
}
