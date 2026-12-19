// Package orchestrator owns the run state machine
// (.docs/03-architecture/control-plane.md#run-state-machine): Transition is
// the one function that changes a run's status. It also creates runs with
// their first job, cancels runs, and holds the run workers.
package orchestrator

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/august-dev/august/backend/internal/jobs"
	"github.com/august-dev/august/backend/internal/store"
)

// Errors.
var (
	// ErrIllegal is a move the state machine does not allow.
	ErrIllegal = errors.New("illegal run transition")
	// ErrStale means the run changed status since it was read.
	ErrStale = errors.New("run changed meanwhile")
	// ErrNotCancelable means the run is past the point where it can be
	// canceled: finished, or triaging and reporting its results.
	ErrNotCancelable = errors.New("run can no longer be canceled")
)

// moves is the state machine: each status and where it may go next.
var moves = map[store.RunStatus][]store.RunStatus{
	store.RunStatusQueued:    {store.RunStatusBooting, store.RunStatusCanceled},
	store.RunStatusBooting:   {store.RunStatusBlocked, store.RunStatusTesting, store.RunStatusCanceled, store.RunStatusTimedOut},
	store.RunStatusTesting:   {store.RunStatusTriaging, store.RunStatusCanceled, store.RunStatusTimedOut},
	store.RunStatusTriaging:  {store.RunStatusReporting},
	store.RunStatusReporting: {store.RunStatusPassed, store.RunStatusFailed},
}

// Legal reports whether a run may move from one status to another.
func Legal(from, to store.RunStatus) bool { return slices.Contains(moves[from], to) }

// Finished reports whether s is final (no move leaves it).
func Finished(s store.RunStatus) bool { return len(moves[s]) == 0 }

// Transition moves run to status to, if the move is legal and the run is
// still in the status it was read with, and enqueues a report of the change.
// A run entering triaging also gets its triage job.
func Transition(ctx context.Context, tx *store.Tx, q jobs.Enqueuer, run store.Run, to store.RunStatus) (store.Run, error) {
	if !Legal(run.Status, to) {
		return run, fmt.Errorf("%w: %s → %s", ErrIllegal, run.Status, to)
	}
	moved, err := tx.TransitionRunStatus(ctx, store.TransitionRunStatusParams{
		OrgID: run.OrgID, ID: run.ID, FromStatus: run.Status, ToStatus: to,
	})
	if errors.Is(err, store.ErrNotFound) {
		return run, fmt.Errorf("%w: run %s is no longer %s", ErrStale, run.ID, run.Status)
	}
	if err != nil {
		return run, fmt.Errorf("transition run: %w", err)
	}
	if to == store.RunStatusTriaging {
		if err := q.Enqueue(ctx, tx, jobs.TriageRun{OrgID: moved.OrgID, RunID: moved.ID}); err != nil {
			return run, err
		}
	}
	return moved, report(ctx, tx, q, moved)
}

// report enqueues a report of run's current state.
func report(ctx context.Context, tx *store.Tx, q jobs.Enqueuer, run store.Run) error {
	return q.Enqueue(ctx, tx, jobs.ReportRun{OrgID: run.OrgID, RunID: run.ID})
}

// CreateRun inserts a run and its orchestrate job in tx. A run for a pull
// request supersedes the PR's older runs that are still in flight: they are
// canceled, since their results would describe outdated code.
func CreateRun(ctx context.Context, tx *store.Tx, q jobs.Enqueuer, p store.CreateRunParams) (store.Run, error) {
	run, err := insertRun(ctx, tx, q, p)
	if err != nil {
		return store.Run{}, err
	}
	if err := q.Enqueue(ctx, tx, jobs.OrchestrateRun{OrgID: run.OrgID, RunID: run.ID}); err != nil {
		return store.Run{}, err
	}
	return run, report(ctx, tx, q, run)
}

// RegisterSelfHosted inserts a self-hosted run in tx and moves it straight
// to booting: the customer's runner registering it is already running, so
// there is no orchestrate job. Superseding works as in CreateRun.
func RegisterSelfHosted(ctx context.Context, tx *store.Tx, q jobs.Enqueuer, p store.CreateRunParams) (store.Run, error) {
	p.Mode = store.RunModeSelfhosted
	run, err := insertRun(ctx, tx, q, p)
	if err != nil {
		return store.Run{}, err
	}
	return Transition(ctx, tx, q, run, store.RunStatusBooting)
}

// insertRun cancels the runs p supersedes and inserts p.
func insertRun(ctx context.Context, tx *store.Tx, q jobs.Enqueuer, p store.CreateRunParams) (store.Run, error) {
	if p.PrNumber != nil {
		older, err := tx.LockActivePRRuns(ctx, store.LockActivePRRunsParams{RepoID: p.RepoID, PrNumber: p.PrNumber})
		if err != nil {
			return store.Run{}, fmt.Errorf("find superseded runs: %w", err)
		}
		for _, r := range older {
			if _, err := Transition(ctx, tx, q, r, store.RunStatusCanceled); err != nil {
				return store.Run{}, err
			}
		}
	}
	run, err := tx.CreateRun(ctx, p)
	if err != nil {
		return store.Run{}, fmt.Errorf("create run: %w", err)
	}
	return run, nil
}

// Cancel stops a run that is queued, booting or testing.
func Cancel(ctx context.Context, tx *store.Tx, q jobs.Enqueuer, run store.Run) (store.Run, error) {
	locked, err := tx.LockRun(ctx, store.LockRunParams{OrgID: run.OrgID, ID: run.ID})
	if err != nil {
		return run, fmt.Errorf("lock run: %w", err)
	}
	if !Legal(locked.Status, store.RunStatusCanceled) {
		return locked, fmt.Errorf("%w: it is %s", ErrNotCancelable, locked.Status)
	}
	return Transition(ctx, tx, q, locked, store.RunStatusCanceled)
}
