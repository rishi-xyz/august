// Package results takes in what a run's runner reports (checklist 3.6):
// phase progress while it works, then its findings, which finish the run.
// Until AI triage exists (phase 5), a run passes or fails on the severity of
// its new findings alone.
package results

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/google/uuid"

	"github.com/august-dev/august/backend/internal/jobs"
	"github.com/august-dev/august/backend/internal/orchestrator"
	"github.com/august-dev/august/backend/internal/store"
)

// Errors.
var (
	// ErrInvalid is a report that cannot be recorded as sent.
	ErrInvalid = errors.New("invalid report")
	// ErrNotReady is results for a run still booting without a blocker:
	// the boot phase must pass (moving the run to testing) first.
	ErrNotReady = errors.New("the run has not finished booting")
)

// Limits on one report, as api/openapi.yaml states them.
const (
	maxEvents      = 100
	maxFindings    = 1000
	maxEvidence    = 20
	maxReproSteps  = 50
	maxTitle       = 300
	maxFingerprint = 200
	maxText        = 20000
)

// DefaultFailOn is the least severe new finding that fails a run when the
// runner does not say (.docs/03-architecture/config-spec.md, fail_on).
const DefaultFailOn = store.SeverityHigh

// Event is one phase update.
type Event struct {
	Phase  store.Phase
	Status store.PhaseStatus
	// Summary is a JSON object of counts for the dashboard; nil keeps the last one.
	Summary []byte
}

// Finding is a finding as the runner reports it.
type Finding struct {
	Phase        store.Phase
	Kind         store.FindingKind
	Severity     store.Severity
	Title        string
	Detail       string
	Fingerprint  string
	Location     []byte // a JSON object
	ReproSteps   []string
	SuggestedFix *string
	Confidence   float32
	// Evidence are artifacts of the same run.
	Evidence []uuid.UUID
}

// Outcome is how the run ended.
type Outcome struct {
	Status      store.RunStatus
	Findings    int
	NewFindings int
}

// Service records runner reports.
type Service struct {
	store *store.Store
	jobs  jobs.Enqueuer
}

// New returns a Service.
func New(s *store.Store, q jobs.Enqueuer) *Service { return &Service{store: s, jobs: q} }

// Progress records phase updates in order. The boot phase passing moves a
// booting run to testing.
func (s *Service) Progress(ctx context.Context, run store.Run, events []Event) error {
	if len(events) == 0 || len(events) > maxEvents {
		return fmt.Errorf("%w: send 1 to %d events at a time", ErrInvalid, maxEvents)
	}
	for i, e := range events {
		if !e.Phase.Valid() || !e.Status.Valid() {
			return fmt.Errorf("%w: event %d: unknown phase %q or status %q", ErrInvalid, i, e.Phase, e.Status)
		}
	}
	return s.locked(ctx, run, func(tx *store.Tx, r store.Run) error {
		var err error
		for _, e := range events {
			summary := e.Summary
			if summary == nil {
				summary = []byte("{}")
			}
			if err := tx.UpsertRunPhase(ctx, store.UpsertRunPhaseParams{
				OrgID: r.OrgID, RunID: r.ID, Phase: e.Phase, Status: e.Status, Summary: summary,
			}); err != nil {
				return fmt.Errorf("record phase %s: %w", e.Phase, err)
			}
			if e.Phase == store.PhaseBoot && e.Status == store.PhaseStatusPassed && r.Status == store.RunStatusBooting {
				if r, err = orchestrator.Transition(ctx, tx, s.jobs, r, store.RunStatusTesting); err != nil {
					return err
				}
			}
		}
		return nil
	})
}

// Record stores the run's findings and finishes it: a blocker ends a booting
// run as blocked; a testing run passes unless a new finding is at least as
// severe as failOn. Everything is stored or nothing is.
func (s *Service) Record(ctx context.Context, run store.Run, findings []Finding, failOn store.Severity) (Outcome, error) {
	if !failOn.Valid() {
		return Outcome{}, fmt.Errorf("%w: unknown severity %q", ErrInvalid, failOn)
	}
	if len(findings) > maxFindings {
		return Outcome{}, fmt.Errorf("%w: at most %d findings", ErrInvalid, maxFindings)
	}
	for i, f := range findings {
		if err := check(f); err != nil {
			return Outcome{}, fmt.Errorf("%w: finding %d: %w", ErrInvalid, i, err)
		}
	}
	var out Outcome
	err := s.locked(ctx, run, func(tx *store.Tx, r store.Run) error {
		failing, blocker := false, false
		for i, f := range findings {
			isNew, err := insert(ctx, tx, r, f)
			if err != nil {
				return fmt.Errorf("finding %d: %w", i, err)
			}
			out.Findings++
			if isNew {
				out.NewFindings++
				failing = failing || atLeast(f.Severity, failOn)
			}
			blocker = blocker || f.Kind == store.FindingKindBlocker
		}
		r, err := finish(ctx, tx, s.jobs, r, blocker, failing)
		out.Status = r.Status
		return err
	})
	return out, err
}

// locked runs fn in a transaction holding run's row lock, with the run as
// it is now.
func (s *Service) locked(ctx context.Context, run store.Run, fn func(*store.Tx, store.Run) error) error {
	return s.store.WithTx(ctx, func(tx *store.Tx) error {
		r, err := tx.LockRun(ctx, store.LockRunParams{OrgID: run.OrgID, ID: run.ID})
		if err != nil {
			return fmt.Errorf("lock run: %w", err)
		}
		return fn(tx, r)
	})
}

// check validates what the database would otherwise refuse with a less
// helpful error.
func check(f Finding) error {
	switch {
	case !f.Phase.Valid() || !f.Kind.Valid() || !f.Severity.Valid():
		return fmt.Errorf("unknown phase %q, kind %q or severity %q", f.Phase, f.Kind, f.Severity)
	case f.Title == "" || len(f.Title) > maxTitle:
		return fmt.Errorf("title must be 1 to %d bytes", maxTitle)
	case f.Fingerprint == "" || len(f.Fingerprint) > maxFingerprint:
		return fmt.Errorf("fingerprint must be 1 to %d bytes", maxFingerprint)
	case f.Confidence < 0 || f.Confidence > 1:
		return errors.New("confidence must be between 0 and 1")
	case len(f.Evidence) > maxEvidence || len(f.ReproSteps) > maxReproSteps:
		return fmt.Errorf("at most %d evidence and %d repro steps", maxEvidence, maxReproSteps)
	case len(f.Detail) > maxText || (f.SuggestedFix != nil && len(*f.SuggestedFix) > maxText):
		return fmt.Errorf("detail and suggested_fix are at most %d bytes", maxText)
	}
	return nil
}

// insert stores one finding with its evidence and reports whether it is new
// to the repository.
func insert(ctx context.Context, tx *store.Tx, run store.Run, f Finding) (bool, error) {
	for _, id := range f.Evidence {
		owner, err := tx.GetArtifactRun(ctx, store.GetArtifactRunParams{OrgID: run.OrgID, ID: id})
		if errors.Is(err, store.ErrNotFound) || (err == nil && owner != run.ID) {
			return false, fmt.Errorf("%w: evidence %s is not an artifact of this run", ErrInvalid, id)
		}
		if err != nil {
			return false, fmt.Errorf("load evidence: %w", err)
		}
	}
	seen, err := tx.FingerprintSeenBefore(ctx, store.FingerprintSeenBeforeParams{
		OrgID: run.OrgID, RepoID: run.RepoID, Fingerprint: f.Fingerprint, RunID: run.ID,
	})
	if err != nil {
		return false, fmt.Errorf("dedupe: %w", err)
	}
	location, steps := f.Location, f.ReproSteps
	if location == nil {
		location = []byte("{}")
	}
	if steps == nil {
		steps = []string{}
	}
	row, err := tx.CreateFinding(ctx, store.CreateFindingParams{
		OrgID: run.OrgID, RepoID: run.RepoID, RunID: run.ID, Phase: f.Phase, Kind: f.Kind, Severity: f.Severity,
		Title: f.Title, Detail: f.Detail, Fingerprint: f.Fingerprint, Location: location, ReproSteps: steps,
		SuggestedFix: f.SuggestedFix, Confidence: f.Confidence, IsNew: !seen,
	})
	if err != nil {
		return false, fmt.Errorf("store: %w", err)
	}
	for _, id := range f.Evidence {
		if err := tx.AddFindingEvidence(ctx, store.AddFindingEvidenceParams{OrgID: run.OrgID, FindingID: row.ID, ArtifactID: id}); err != nil {
			return false, fmt.Errorf("link evidence: %w", err)
		}
	}
	return !seen, nil
}

// finish moves the run to its final status.
func finish(ctx context.Context, tx *store.Tx, q jobs.Enqueuer, run store.Run, blocker, failing bool) (store.Run, error) {
	if run.Status == store.RunStatusBooting {
		if !blocker {
			return run, ErrNotReady
		}
		return orchestrator.Transition(ctx, tx, q, run, store.RunStatusBlocked)
	}
	final := store.RunStatusPassed
	if failing {
		final = store.RunStatusFailed
	}
	var err error
	for _, to := range []store.RunStatus{store.RunStatusTriaging, store.RunStatusReporting, final} {
		if run, err = orchestrator.Transition(ctx, tx, q, run, to); err != nil {
			return run, err
		}
	}
	return run, nil
}

// atLeast reports whether s is as severe as min or more (the enum lists the
// most severe first).
func atLeast(s, minimum store.Severity) bool {
	all := store.AllSeverityValues()
	return slices.Index(all, s) <= slices.Index(all, minimum)
}
