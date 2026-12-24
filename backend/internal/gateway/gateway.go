// Package gateway is the control plane's LLM gateway (checklist 4.1,
// .docs/03-architecture/test-agent.md#llm-gateway): a cloud run's agent
// calls its models through it, never with a provider key of its own. On top
// of runner/llm's providers and request policy it refuses a run whose budget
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
	"github.com/august-dev/august/backend/internal/models"
	"github.com/august-dev/august/backend/internal/store"

	"github.com/august-dev/august/runner/llm"
)

// Errors, besides llm.ErrInvalid and *llm.Upstream.
var (
	// ErrDisabled means neither the org nor August has a provider.
	ErrDisabled = errors.New("no AI model provider is configured")
	// ErrBudget means the run has spent its budget.
	ErrBudget = errors.New("the run's LLM budget is spent")
	// ErrSelfHosted refuses a self-hosted run: it calls the model with the
	// customer's own key, never August's.
	ErrSelfHosted = errors.New("a self-hosted run uses its own LLM key, not the gateway")
)

// Service forwards cloud runs' model calls.
type Service struct {
	store *store.Store
	// def calls August's default provider; nil when there is none.
	def    *llm.Client
	own    *models.Service
	budget decimal.Decimal
}

// New returns a Service that calls an org's own provider (own), or else the
// default one in c. An org with neither gets ErrDisabled.
func New(s *store.Store, c config.LLM, own *models.Service) *Service {
	g := &Service{store: s, own: own, budget: c.RunBudgetUSD}
	if c.Provider != nil {
		g.def = llm.NewClient(c.Provider)
	}
	return g
}

// Default is August's default provider, or nil.
func (g *Service) Default() *llm.Provider {
	if g.def == nil {
		return nil
	}
	return g.def.Provider()
}

// client calls the provider orgID's requests go to. An org's own provider
// that fails is never replaced by August's: the org chose where its data goes.
func (g *Service) client(ctx context.Context, orgID uuid.UUID) (*llm.Client, error) {
	c, err := g.own.ForOrg(ctx, orgID)
	if errors.Is(err, models.ErrNone) {
		c, err = g.def, nil
	}
	if err == nil && c == nil {
		err = ErrDisabled
	}
	return c, err
}

// Models is the model for each purpose, for the config of a run of orgID.
// Without a provider the calls fail, so the default names do no harm.
func (g *Service) Models(ctx context.Context, orgID uuid.UUID) (map[string]string, error) {
	c, err := g.client(ctx, orgID)
	if errors.Is(err, ErrDisabled) {
		return llm.PurposeModels, nil
	}
	if err != nil {
		return nil, err
	}
	return c.Provider().Models, nil
}

// Call forwards one Messages request for run and returns the provider's
// reply. The run's spending is checked before the call, so concurrent
// calls can each overshoot the budget by at most their own cost.
func (g *Service) Call(ctx context.Context, run store.Run, purpose store.LlmPurpose, body []byte) ([]byte, error) {
	if run.Mode != store.RunModeCloud {
		return nil, ErrSelfHosted
	}
	if !purpose.Valid() || purpose == store.LlmPurposeSetup { // setup is AskForRepo's
		return nil, fmt.Errorf("%w: purpose %q is not for runs", llm.ErrInvalid, purpose)
	}
	c, err := g.client(ctx, run.OrgID)
	if err != nil {
		return nil, err
	}
	req, err := c.Provider().Check(body)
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
	return g.forward(ctx, c, req, store.RecordLLMCallParams{OrgID: run.OrgID, RunID: &run.ID, Purpose: purpose})
}

// AskForRun asks p about run, as Call does, and returns the reply for DecodeReply.
func (g *Service) AskForRun(ctx context.Context, run store.Run, p Prompt) ([]byte, error) {
	c, err := g.client(ctx, run.OrgID)
	if err != nil {
		return nil, err
	}
	body, err := p.Body(c.Provider())
	if err != nil {
		return nil, err
	}
	return g.Call(ctx, run, p.Purpose, body)
}

// AskForRepo asks p about a repository outside any run (purpose setup) and
// logs its cost against the repository. There is no run budget here: the
// caller limits how often it asks.
func (g *Service) AskForRepo(ctx context.Context, orgID, repoID uuid.UUID, p Prompt) ([]byte, error) {
	c, err := g.client(ctx, orgID)
	if err != nil {
		return nil, err
	}
	body, err := p.Body(c.Provider())
	if err != nil {
		return nil, err
	}
	req, err := c.Provider().Check(body)
	if err != nil {
		return nil, err
	}
	return g.forward(ctx, c, req, store.RecordLLMCallParams{OrgID: orgID, RepoID: &repoID, Purpose: p.Purpose})
}

// forward sends req and logs the call; who names what it was made for.
func (g *Service) forward(ctx context.Context, c *llm.Client, req llm.Request, who store.RecordLLMCallParams) ([]byte, error) {
	call, err := c.Forward(ctx, req)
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
