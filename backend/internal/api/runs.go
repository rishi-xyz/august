package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"

	"github.com/google/uuid"

	"github.com/august-dev/august/backend/internal/githubapp"
	"github.com/august-dev/august/backend/internal/orchestrator"
	"github.com/august-dev/august/backend/internal/store"
)

// Page sizes for the runs list.
const (
	defaultRunPage = 50
	maxRunPage     = 100
)

// ListRuns lists the org's runs, newest first.
func (s *Server) ListRuns(ctx context.Context, req ListRunsRequestObject) (ListRunsResponseObject, error) {
	a, err := access(ctx)
	if err != nil {
		return nil, err
	}
	limit := defaultRunPage
	if req.Params.Limit != nil {
		limit = min(max(*req.Params.Limit, 1), maxRunPage)
	}
	if req.Params.Status != nil && !req.Params.Status.Valid() {
		return nil, problem(http.StatusBadRequest, "unknown status")
	}
	rows, err := s.Store.ListRuns(ctx, store.ListRunsParams{
		OrgID: a.Org.ID, RepoID: req.Params.RepoId, Status: (*store.RunStatus)(req.Params.Status), BeforeID: req.Params.Before, PageSize: int32(limit), //nolint:gosec // limit ≤ maxRunPage
	})
	if err != nil {
		return nil, err
	}
	page := RunPage{Runs: make([]Run, len(rows))}
	for i, r := range rows {
		page.Runs[i] = toRun(store.GetRunViewRow(r))
	}
	if len(rows) == limit {
		page.NextBefore = &rows[len(rows)-1].Run.ID
	}
	return ListRuns200JSONResponse(page), nil
}

// GetRun returns one run with its phases and flow runs.
func (s *Server) GetRun(ctx context.Context, req GetRunRequestObject) (GetRunResponseObject, error) {
	a, err := access(ctx)
	if err != nil {
		return nil, err
	}
	r, err := s.Store.GetRunView(ctx, store.GetRunViewParams{OrgID: a.Org.ID, ID: req.RunId})
	if errors.Is(err, store.ErrNotFound) {
		return nil, problem(http.StatusNotFound, "no such run")
	}
	if err != nil {
		return nil, err
	}
	phases, err := s.Store.ListRunPhases(ctx, store.ListRunPhasesParams{OrgID: a.Org.ID, RunID: r.Run.ID})
	if err != nil {
		return nil, err
	}
	flows, err := s.Store.ListRunFlowRuns(ctx, store.ListRunFlowRunsParams{OrgID: a.Org.ID, RunID: r.Run.ID})
	if err != nil {
		return nil, err
	}
	page, err := s.GitHub.RepoURL(r.RepoFullName)
	if err != nil {
		return nil, err
	}
	out := RunDetail{Run: toRun(r), RepoUrl: page.String(), Phases: make([]RunPhase, len(phases)), FlowRuns: make([]RunFlow, len(flows))}
	for i, p := range phases {
		out.Phases[i] = RunPhase{Phase: Phase(p.Phase), Status: PhaseStatus(p.Status), StartedAt: p.StartedAt, FinishedAt: p.FinishedAt}
		if err := json.Unmarshal(p.Summary, &out.Phases[i].Summary); err != nil {
			return nil, fmt.Errorf("decode the summary of phase %s: %w", p.Phase, err)
		}
	}
	for i, f := range flows {
		out.FlowRuns[i] = RunFlow{
			Id: f.ID, FlowId: f.FlowID, FlowName: f.FlowName, FlowVersion: f.FlowVersion, Mode: FlowRunMode(f.Mode),
			Status: FlowRunStatus(f.Status), DurationMs: f.DurationMs, Steps: f.Steps, HealedSteps: f.HealedSteps, CreatedAt: f.CreatedAt,
		}
	}
	return GetRun200JSONResponse(out), nil
}

// orgRun returns a run of the caller's org, or a 404 problem.
func (s *Server) orgRun(ctx context.Context, id uuid.UUID) (store.Run, error) {
	a, err := access(ctx)
	if err != nil {
		return store.Run{}, err
	}
	run, err := s.Store.GetRun(ctx, store.GetRunParams{OrgID: a.Org.ID, ID: id})
	if errors.Is(err, store.ErrNotFound) {
		return store.Run{}, problem(http.StatusNotFound, "no such run")
	}
	return run, err
}

// CancelRun cancels a run that is queued, booting or testing.
func (s *Server) CancelRun(ctx context.Context, req CancelRunRequestObject) (CancelRunResponseObject, error) {
	a, err := access(ctx)
	if err != nil {
		return nil, err
	}
	var view store.GetRunViewRow
	err = s.Store.WithTx(ctx, func(tx *store.Tx) error {
		if view, err = tx.GetRunView(ctx, store.GetRunViewParams{OrgID: a.Org.ID, ID: req.RunId}); err != nil {
			return err
		}
		view.Run, err = orchestrator.Cancel(ctx, tx, s.Jobs, view.Run)
		return err
	})
	switch {
	case errors.Is(err, store.ErrNotFound):
		return nil, problem(http.StatusNotFound, "no such run")
	case errors.Is(err, orchestrator.ErrNotCancelable):
		return nil, problem(http.StatusConflict, err.Error())
	case err != nil:
		return nil, err
	}
	return CancelRun200JSONResponse(toRun(view)), nil
}

// StartRun queues a manual run on a branch's latest commit.
func (s *Server) StartRun(ctx context.Context, req StartRunRequestObject) (StartRunResponseObject, error) {
	a, err := access(ctx)
	if err != nil {
		return nil, err
	}
	branch := ""
	if req.Body.Branch != nil {
		branch = *req.Body.Branch
	}
	run, err := s.GitHub.StartRun(ctx, a, req.RepoId, branch)
	switch {
	case errors.Is(err, githubapp.ErrDisabled), errors.Is(err, githubapp.ErrNoRepo), errors.Is(err, githubapp.ErrNoBranch):
		return nil, problem(http.StatusNotFound, err.Error())
	case errors.Is(err, githubapp.ErrRepoInactive):
		return nil, problem(http.StatusConflict, err.Error())
	case err != nil:
		return nil, err
	}
	repo, err := s.Store.GetRepo(ctx, store.GetRepoParams{OrgID: a.Org.ID, ID: run.RepoID})
	if err != nil {
		return nil, err
	}
	return StartRun201JSONResponse(toRun(store.GetRunViewRow{Run: run, RepoFullName: repo.FullName})), nil
}

// toRun maps a run to the API shape.
func toRun(v store.GetRunViewRow) Run {
	r := v.Run
	return Run{
		Id: r.ID, RepoId: r.RepoID, RepoFullName: v.RepoFullName, Findings: v.Findings, NewFindings: v.NewFindings, Trigger: RunTrigger(r.Trigger), PrNumber: r.PrNumber,
		HeadSha: r.HeadSha, BaseSha: r.BaseSha, Branch: r.Branch, Mode: RunMode(r.Mode), Status: RunStatus(r.Status),
		FromFork: r.FromFork, CostUsd: r.CostUsd.StringFixed(6), CreatedAt: r.CreatedAt, StartedAt: r.StartedAt, FinishedAt: r.FinishedAt,
	}
}
