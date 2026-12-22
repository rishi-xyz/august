// Package gateway is the control plane's LLM gateway (checklist 4.1,
// .docs/03-architecture/test-agent.md#llm-gateway): a cloud run's agent
// calls Claude through it, never with a provider key of its own. On top of
// runner/llm's model list and request policy it refuses a run whose budget
// is spent and logs every call's tokens and cost in llm_calls. The control
// plane's own model calls go through it too.
package gateway

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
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
	if !purpose.Valid() || purpose == store.LlmPurposeSetup { // setup is CallForRepo's
		return nil, fmt.Errorf("%w: purpose %q is not for runs", llm.ErrInvalid, purpose)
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
	return g.forward(ctx, req, store.RecordLLMCallParams{OrgID: run.OrgID, RunID: &run.ID, Purpose: purpose})
}

// CallForRepo forwards one of the control plane's own requests about a
// repository outside any run (purpose setup) and logs its cost against the
// repository. There is no run budget here: the caller limits how often it asks.
func (g *Service) CallForRepo(ctx context.Context, orgID, repoID uuid.UUID, purpose store.LlmPurpose, body []byte) ([]byte, error) {
	if g.client == nil {
		return nil, ErrDisabled
	}
	req, err := llm.Check(body)
	if err != nil {
		return nil, err
	}
	return g.forward(ctx, req, store.RecordLLMCallParams{OrgID: orgID, RepoID: &repoID, Purpose: purpose})
}

// forward sends req and logs the call; who names what it was made for.
func (g *Service) forward(ctx context.Context, req llm.Request, who store.RecordLLMCallParams) ([]byte, error) {
	call, err := g.client.Forward(ctx, req)
	if err != nil {
		return nil, err
	}
	u, rec := call.Usage, who
	rec.Model, rec.CostUsd = req.Model, call.Cost
	rec.InputTokens, rec.OutputTokens = u.InputTokens, u.OutputTokens
	rec.CacheWriteTokens, rec.CacheReadTokens = u.CacheCreationInputTokens, u.CacheReadInputTokens
	rec.LatencyMs = int32(min(call.Latency.Milliseconds(), 1<<31-1)) //nolint:gosec // bounded above
	if err := g.store.RecordLLMCall(ctx, rec); err != nil {
		return nil, fmt.Errorf("record the call: %w", err)
	}
	return call.Reply, nil
}
