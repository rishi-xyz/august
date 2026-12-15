// Package maintenance holds housekeeping jobs: deleting rows that have
// expired or outlived their use.
package maintenance

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/riverqueue/river"

	"github.com/august-dev/august/backend/internal/jobs"
	"github.com/august-dev/august/backend/internal/store"
)

// Retention after expiry or receipt.
const (
	// webhookDeliveryRetention outlasts GitHub's redelivery window, so a
	// redelivered event is still recognized.
	webhookDeliveryRetention = 7 * 24 * time.Hour
	// rateLimitRetention outlasts the longest rate-limit window.
	rateLimitRetention = 24 * time.Hour
	// inviteRetention keeps unaccepted invites a while after expiry, so
	// admins can see who never joined. Accepted invites are kept.
	inviteRetention = 30 * 24 * time.Hour
	// runnerRequestRetention is how long Idempotency-Key replies are kept
	// (api/openapi.yaml, IdempotencyKey).
	runnerRequestRetention = 7 * 24 * time.Hour
	cleanupEvery           = time.Hour
)

// CleanupWorker works jobs.Cleanup.
type CleanupWorker struct {
	river.WorkerDefaults[jobs.Cleanup]
	Store *store.Store
	Log   *slog.Logger
	// Now is the clock; nil means time.Now.
	Now func() time.Time
}

// Work deletes expired and outdated rows.
func (w *CleanupWorker) Work(ctx context.Context, _ *river.Job[jobs.Cleanup]) error {
	now := clock(w.Now)
	steps := []struct {
		what   string
		delete func(context.Context, time.Time) (int64, error)
		before time.Time
	}{
		{"expired sessions", w.Store.DeleteSessionsExpiredBefore, now},
		{"expired sign-in tokens", w.Store.DeleteLoginTokensExpiredBefore, now},
		{"old webhook deliveries", w.Store.DeleteWebhookDeliveriesBefore, now.Add(-webhookDeliveryRetention)},
		{"old rate-limit windows", w.Store.DeleteRateLimitsBefore, now.Add(-rateLimitRetention)},
		{"long-expired invites", w.Store.DeleteInvitesExpiredBefore, now.Add(-inviteRetention)},
		{"expired run tokens", w.Store.DeleteRunTokensExpiredBefore, now},
		{"old runner requests", w.Store.DeleteRunnerRequestsBefore, now.Add(-runnerRequestRetention)},
	}
	for _, s := range steps {
		n, err := s.delete(ctx, s.before)
		if err != nil {
			return fmt.Errorf("delete %s: %w", s.what, err)
		}
		if n > 0 {
			w.Log.InfoContext(ctx, "cleanup", "deleted", s.what, "rows", n)
		}
	}
	return nil
}

// clock returns now() or, if now is nil, the current time.
func clock(now func() time.Time) time.Time {
	if now != nil {
		return now()
	}
	return time.Now()
}

// PeriodicJobs are the housekeeping jobs.
func PeriodicJobs() []*river.PeriodicJob {
	return []*river.PeriodicJob{
		river.NewPeriodicJob(river.PeriodicInterval(cleanupEvery), func() (river.JobArgs, *river.InsertOpts) {
			return jobs.Cleanup{}, nil
		}, &river.PeriodicJobOpts{RunOnStart: true}),
		river.NewPeriodicJob(river.PeriodicInterval(retentionEvery), func() (river.JobArgs, *river.InsertOpts) {
			return jobs.Retention{}, nil
		}, nil),
	}
}
