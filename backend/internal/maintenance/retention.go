package maintenance

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/riverqueue/river"

	"github.com/august-dev/august/backend/internal/blob"
	"github.com/august-dev/august/backend/internal/jobs"
	"github.com/august-dev/august/backend/internal/store"
)

// RunRetention is how long each plan keeps finished runs, with their
// phases, findings and artifacts (.docs/03-architecture/data-model.md).
var RunRetention = map[store.OrgPlan]time.Duration{
	store.OrgPlanFree:       7 * 24 * time.Hour,
	store.OrgPlanTeam:       90 * 24 * time.Hour,
	store.OrgPlanEnterprise: 365 * 24 * time.Hour,
}

const (
	// pendingUploadTTL is how long a prepared upload may stay incomplete.
	pendingUploadTTL = 24 * time.Hour
	retentionEvery   = 24 * time.Hour
	// retentionBatch bounds each query, so a large backlog is pruned in steps.
	retentionBatch = 200
)

// RetentionWorker works jobs.Retention. Objects are deleted before their
// rows, so a failure leaves rows that the next run retries, never objects
// that nothing points to.
type RetentionWorker struct {
	river.WorkerDefaults[jobs.Retention]
	Store *store.Store
	Blobs *blob.Store
	Log   *slog.Logger
	// Now is the clock; nil means time.Now.
	Now func() time.Time
}

// Work prunes expired runs and abandoned uploads.
func (w *RetentionWorker) Work(ctx context.Context, _ *river.Job[jobs.Retention]) error {
	now := clock(w.Now)
	for _, plan := range store.AllOrgPlanValues() {
		if err := w.pruneRuns(ctx, plan, now.Add(-RunRetention[plan])); err != nil {
			return err
		}
	}
	return w.pruneUploads(ctx, now.Add(-pendingUploadTTL))
}

// Timeout allows a large backlog.
func (*RetentionWorker) Timeout(*river.Job[jobs.Retention]) time.Duration { return time.Hour }

func (w *RetentionWorker) pruneRuns(ctx context.Context, plan store.OrgPlan, cutoff time.Time) error {
	deleted := 0
	for {
		runs, err := w.Store.ListExpiredRuns(ctx, store.ListExpiredRunsParams{Plan: plan, Cutoff: cutoff, MaxRuns: retentionBatch})
		if err != nil {
			return fmt.Errorf("list expired %s runs: %w", plan, err)
		}
		for _, r := range runs {
			keys, err := w.Store.ListRunArtifactKeys(ctx, store.ListRunArtifactKeysParams{OrgID: r.OrgID, RunID: r.ID})
			if err != nil {
				return fmt.Errorf("list artifacts of run %s: %w", r.ID, err)
			}
			if err := w.Blobs.Delete(ctx, keys); err != nil {
				return err
			}
			if err := w.Store.DeleteRun(ctx, store.DeleteRunParams(r)); err != nil {
				return fmt.Errorf("delete run %s: %w", r.ID, err)
			}
		}
		deleted += len(runs)
		if len(runs) < retentionBatch {
			break
		}
	}
	if deleted > 0 {
		w.Log.InfoContext(ctx, "retention: deleted runs", "plan", plan, "runs", deleted)
	}
	return nil
}

func (w *RetentionWorker) pruneUploads(ctx context.Context, before time.Time) error {
	deleted := 0
	for {
		rows, err := w.Store.ListStaleUploads(ctx, store.ListStaleUploadsParams{Before: before, MaxRows: retentionBatch})
		if err != nil {
			return fmt.Errorf("list stale uploads: %w", err)
		}
		keys := make([]string, len(rows))
		for i, r := range rows {
			keys[i] = r.S3Key
		}
		if err := w.Blobs.Delete(ctx, keys); err != nil {
			return err
		}
		for _, r := range rows {
			if err := w.Store.DeleteArtifact(ctx, store.DeleteArtifactParams{OrgID: r.OrgID, ID: r.ID}); err != nil {
				return fmt.Errorf("delete artifact %s: %w", r.ID, err)
			}
		}
		deleted += len(rows)
		if len(rows) < retentionBatch {
			break
		}
	}
	if deleted > 0 {
		w.Log.InfoContext(ctx, "retention: deleted abandoned uploads", "artifacts", deleted)
	}
	return nil
}
