package orchestrator

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/riverqueue/river"

	"github.com/august-dev/august/backend/internal/jobs"
	"github.com/august-dev/august/backend/internal/store"
	"github.com/august-dev/august/backend/internal/token"
)

// Launcher creates a run's sandbox and starts the runner in it (phase 3,
// .docs/03-architecture/sandbox.md), handing it token for the runner API.
// Launch must be idempotent: after a crash it may be called again for the
// same run, with a new token that replaces the old one.
type Launcher interface {
	Launch(ctx context.Context, run store.Run, token string) error
}

// ErrNoSandbox is returned by NoSandbox.
var ErrNoSandbox = errors.New("no sandbox provider is configured")

// NoSandbox is the Launcher when none is configured (AUGUST_LAUNCHER;
// backend/internal/launch is the real one). Its runs stay booting until
// the reaper times them out.
type NoSandbox struct{}

// Launch always fails with ErrNoSandbox.
func (NoSandbox) Launch(context.Context, store.Run, string) error { return ErrNoSandbox }

// tokenMargin is how long a run token outlives RunTimeout, so a run's last
// reports are accepted while the reaper catches up.
const tokenMargin = 10 * time.Minute

// MintToken gives run a new run token, replacing any earlier one, and
// returns it with its expiry: runTimeout (config.Config.RunTimeout) plus
// tokenMargin. Only its hash is stored.
func MintToken(ctx context.Context, q *store.Queries, run store.Run, runTimeout time.Duration) (string, time.Time, error) {
	tok, hash := token.New()
	expires := time.Now().Add(runTimeout + tokenMargin)
	if err := q.ReplaceRunToken(ctx, store.ReplaceRunTokenParams{
		TokenHash: hash, OrgID: run.OrgID, RunID: run.ID, ExpiresAt: expires,
	}); err != nil {
		return "", time.Time{}, fmt.Errorf("store run token: %w", err)
	}
	return tok, expires, nil
}

// OrchestrateWorker starts a queued run: it moves it to booting, mints the
// run's token and hands both to the Launcher. A run canceled meanwhile is
// left alone.
type OrchestrateWorker struct {
	river.WorkerDefaults[jobs.OrchestrateRun]
	Store    *store.Store
	Jobs     jobs.Enqueuer
	Launcher Launcher
	// RunTimeout bounds the run (config.Config.RunTimeout); its token lasts
	// that long plus tokenMargin.
	RunTimeout time.Duration
	Log        *slog.Logger
}

// Work runs one job.
func (w *OrchestrateWorker) Work(ctx context.Context, job *river.Job[jobs.OrchestrateRun]) error {
	var run store.Run
	launch := false
	err := w.Store.WithTx(ctx, func(tx *store.Tx) error {
		var err error
		if run, err = tx.LockRun(ctx, store.LockRunParams{OrgID: job.Args.OrgID, ID: job.Args.RunID}); err != nil {
			return fmt.Errorf("lock run: %w", err)
		}
		switch run.Status {
		case store.RunStatusQueued:
			run, err = Transition(ctx, tx, w.Jobs, run, store.RunStatusBooting)
			launch = err == nil
			return err
		case store.RunStatusBooting:
			launch = true // a retry after a crash between the move and the launch
		}
		return nil
	})
	if err != nil || !launch {
		return err
	}
	log := w.Log.With("run", run.ID, "org", run.OrgID)
	tok, _, err := MintToken(ctx, w.Store.Queries, run, w.RunTimeout)
	if err != nil {
		return err
	}
	if err := w.Launcher.Launch(ctx, run, tok); err != nil {
		if errors.Is(err, ErrNoSandbox) {
			log.WarnContext(ctx, "run not started: no sandbox provider; the reaper will time it out")
			return river.JobCancel(err)
		}
		return fmt.Errorf("launch run %s: %w", run.ID, err)
	}
	log.InfoContext(ctx, "run launched")
	return nil
}

// reapBatch bounds how many runs one reap pass times out.
const reapBatch = 100

// ReapWorker times out runs that have worked longer than RunTimeout.
type ReapWorker struct {
	river.WorkerDefaults[jobs.ReapRuns]
	Store *store.Store
	Jobs  jobs.Enqueuer
	// RunTimeout is how long a run may work (booting or testing) before it
	// is timed out. (Not "Timeout", which is River's per-job method.)
	RunTimeout time.Duration
	Log        *slog.Logger
}

// Work runs one reap pass.
func (w *ReapWorker) Work(ctx context.Context, _ *river.Job[jobs.ReapRuns]) error {
	cutoff := time.Now().Add(-w.RunTimeout)
	stuck, err := w.Store.ListStuckRuns(ctx, store.ListStuckRunsParams{StartedBefore: &cutoff, MaxRuns: reapBatch})
	if err != nil {
		return fmt.Errorf("list stuck runs: %w", err)
	}
	for _, s := range stuck {
		err := w.Store.WithTx(ctx, func(tx *store.Tx) error {
			run, err := tx.LockRun(ctx, store.LockRunParams(s))
			if err != nil {
				return fmt.Errorf("lock run: %w", err)
			}
			if !Legal(run.Status, store.RunStatusTimedOut) || run.StartedAt == nil || run.StartedAt.After(cutoff) {
				return nil // it moved on meanwhile
			}
			_, err = Transition(ctx, tx, w.Jobs, run, store.RunStatusTimedOut)
			return err
		})
		if err != nil {
			return err
		}
		w.Log.InfoContext(ctx, "run timed out", "run", s.ID, "org", s.OrgID, "timeout", w.RunTimeout.String())
	}
	return nil
}

// reapEvery is how often the reaper runs.
const reapEvery = time.Minute

// PeriodicJobs are the orchestrator's scheduled jobs.
func PeriodicJobs() []*river.PeriodicJob {
	return []*river.PeriodicJob{
		river.NewPeriodicJob(river.PeriodicInterval(reapEvery), func() (river.JobArgs, *river.InsertOpts) {
			return jobs.ReapRuns{}, nil
		}, &river.PeriodicJobOpts{RunOnStart: true}),
	}
}
