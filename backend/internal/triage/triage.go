// Package triage is the run.triage job (checklist 4.8,
// .docs/03-architecture/test-phases.md#triage-rules): once a run's results
// are in, it decides which findings are new against the repository's
// baseline, applies reproduce-before-report and the org's suppressions,
// normalizes severity, asks Claude for a text-only fix for the top new
// findings, and concludes the run by its fail_on.
//
// Model output is only ever stored as a finding's suggested_fix: it never
// changes a finding's kind, severity or status, nor the run's conclusion,
// and nothing applies it (.docs/rules/coding/ai-safety.md).
package triage

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/riverqueue/river"

	"github.com/august-dev/august/backend/internal/gateway"
	"github.com/august-dev/august/backend/internal/jobs"
	"github.com/august-dev/august/backend/internal/orchestrator"
	"github.com/august-dev/august/backend/internal/store"
)

// defaultFailOn applies to a run whose results did not keep a fail_on.
const defaultFailOn = store.SeverityHigh

// Service triages runs.
type Service struct {
	store   *store.Store
	jobs    jobs.Enqueuer
	gateway *gateway.Service
	log     *slog.Logger
}

// Options configure a Service.
type Options struct {
	Store *store.Store
	Jobs  jobs.Enqueuer
	// Gateway asks Claude for suggested fixes, within the run's budget.
	Gateway *gateway.Service
	Log     *slog.Logger
}

// New returns a Service.
func New(o Options) *Service {
	return &Service{store: o.Store, jobs: o.Jobs, gateway: o.Gateway, log: o.Log}
}

// Worker works jobs.TriageRun.
type Worker struct {
	river.WorkerDefaults[jobs.TriageRun]
	Service *Service
}

// Work runs one job.
func (w *Worker) Work(ctx context.Context, job *river.Job[jobs.TriageRun]) error {
	_, err := w.Service.Triage(ctx, job.Args.OrgID, job.Args.RunID)
	return err
}

// Timeout leaves room for the model calls, each bounded by runner/llm.
func (*Worker) Timeout(*river.Job[jobs.TriageRun]) time.Duration { return 30 * time.Minute }

// Triage triages a run in triaging and moves it through reporting to
// passed or failed; a run in any other status is left alone, so a repeated
// job does nothing. It returns the run as it ends.
func (s *Service) Triage(ctx context.Context, orgID, runID uuid.UUID) (store.Run, error) {
	run, findings, err := s.classify(ctx, orgID, runID)
	if err != nil || run.Status != store.RunStatusTriaging {
		return run, err
	}
	s.suggest(ctx, run, findings)
	return s.conclude(ctx, run)
}

// classify stores each finding's verdict and returns the run with its
// findings as triaged.
func (s *Service) classify(ctx context.Context, orgID, runID uuid.UUID) (store.Run, []store.Finding, error) {
	var findings []store.Finding
	var run store.Run
	err := s.store.WithLockedRun(ctx, orgID, runID, func(tx *store.Tx, r store.Run) error {
		if run = r; r.Status != store.RunStatusTriaging {
			return nil
		}
		sups, err := tx.ListSuppressions(ctx, store.ListSuppressionsParams{OrgID: orgID, RepoID: run.RepoID})
		if err != nil {
			return fmt.Errorf("load suppressions: %w", err)
		}
		if findings, err = tx.ListFindingsByRun(ctx, store.ListFindingsByRunParams{OrgID: orgID, RunID: runID}); err != nil {
			return fmt.Errorf("load findings: %w", err)
		}
		for i, f := range findings {
			if findings[i], err = classifyOne(ctx, tx, run, f, sups); err != nil {
				return err
			}
		}
		return nil
	})
	if errors.Is(err, store.ErrNotFound) {
		return run, nil, nil // deleted meanwhile
	}
	return run, findings, err
}

// classifyOne stores f's verdict and returns f as triaged.
func classifyOne(ctx context.Context, tx *store.Tx, run store.Run, f store.Finding, sups []store.Suppression) (store.Finding, error) {
	inBaseline, err := tx.FingerprintInBaseline(ctx, store.FingerprintInBaselineParams{
		OrgID: run.OrgID, RepoID: run.RepoID, Fingerprint: f.Fingerprint, RunID: run.ID,
	})
	if err != nil {
		return f, fmt.Errorf("dedupe %s: %w", f.ID, err)
	}
	v := decide(f, inBaseline, sups)
	f.Kind, f.Severity, f.IsNew, f.SuppressionID, f.Status = v.kind, v.severity, v.isNew, v.suppressed, store.FindingStatusOpen
	if v.suppressed != nil {
		f.Status = store.FindingStatusNotABug
	}
	err = tx.TriageFinding(ctx, store.TriageFindingParams{
		OrgID: run.OrgID, ID: f.ID, Kind: f.Kind, Severity: f.Severity, IsNew: f.IsNew, Status: f.Status, SuppressionID: f.SuppressionID,
	})
	if err != nil {
		return f, fmt.Errorf("store verdict on %s: %w", f.ID, err)
	}
	return f, nil
}

// conclude moves the run through reporting to failed if a triaged finding
// fails it, else passed. It reads the findings again, so the conclusion
// rests on the stored verdicts alone.
func (s *Service) conclude(ctx context.Context, run store.Run) (store.Run, error) {
	err := s.store.WithLockedRun(ctx, run.OrgID, run.ID, func(tx *store.Tx, r store.Run) error {
		if run = r; r.Status != store.RunStatusTriaging {
			return nil
		}
		findings, err := tx.ListFindingsByRun(ctx, store.ListFindingsByRunParams{OrgID: r.OrgID, RunID: r.ID})
		if err != nil {
			return fmt.Errorf("load findings: %w", err)
		}
		failOn := defaultFailOn
		if r.FailOn != nil {
			failOn = *r.FailOn
		}
		final := store.RunStatusPassed
		for _, f := range findings {
			if fails(f, failOn) {
				final = store.RunStatusFailed
			}
		}
		for _, to := range []store.RunStatus{store.RunStatusReporting, final} {
			if run, err = orchestrator.Transition(ctx, tx, s.jobs, run, to); err != nil {
				return err
			}
		}
		return nil
	})
	return run, err
}

// suggest asks Claude for a fix for the most severe new findings that can
// fail the run and have none. Failures only leave findings without one: no
// gateway (self-hosted runs, or no key) or a spent budget skip the rest,
// and a call or reply that fails skips that finding.
func (s *Service) suggest(ctx context.Context, run store.Run, findings []store.Finding) {
	if run.Mode != store.RunModeCloud {
		return // a self-hosted run's findings stay with the customer's own key (phase 6)
	}
	// Most severe first, as triaged.
	findings = slices.Clone(findings)
	slices.SortStableFunc(findings, func(a, b store.Finding) int { return store.CompareSeverity(a.Severity, b.Severity) })
	asked := 0
	for _, f := range findings {
		if asked == maxSuggestions {
			return
		}
		if f.SuggestedFix != nil || f.Status != store.FindingStatusOpen || !f.IsNew || !failingKind(f.Kind) {
			continue
		}
		asked++
		err := s.suggestOne(ctx, run, f)
		switch {
		case errors.Is(err, gateway.ErrDisabled), errors.Is(err, gateway.ErrBudget):
			s.log.InfoContext(ctx, "triage: no more suggested fixes", slog.String("run_id", run.ID.String()), slog.Any("reason", err))
			return
		case err != nil:
			s.log.WarnContext(ctx, "triage: no suggested fix", slog.String("run_id", run.ID.String()),
				slog.String("finding_id", f.ID.String()), slog.Any("error", err))
		}
	}
}

// suggestOne asks for f's fix and stores it.
func (s *Service) suggestOne(ctx context.Context, run store.Run, f store.Finding) error {
	body, err := fixRequest(f)
	if err != nil {
		return err
	}
	reply, err := s.gateway.Call(ctx, run, store.LlmPurposeTriage, body)
	if err != nil {
		return err
	}
	got, err := parseFix(reply)
	if err != nil {
		return fmt.Errorf("%s: %w", promptVersion, err)
	}
	err = s.store.SuggestFix(ctx, store.SuggestFixParams{OrgID: run.OrgID, ID: f.ID, SuggestedFix: &got.Text, FixConfidence: &got.Confidence})
	if err != nil {
		return fmt.Errorf("store the suggestion: %w", err)
	}
	return nil
}
