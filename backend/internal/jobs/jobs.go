// Package jobs defines the background job kinds and the River client that
// runs them (ADR-0004). Arguments carry IDs only; a worker loads the current
// state from the database, so a retried job acts on fresh data. Every worker
// must be idempotent (.docs/03-architecture/control-plane.md#worker).
package jobs

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"

	"github.com/august-dev/august/backend/internal/store"
)

// OrchestrateRun starts a queued run.
type OrchestrateRun struct {
	OrgID uuid.UUID `json:"org_id"`
	RunID uuid.UUID `json:"run_id"`
}

// Kind names the job.
func (OrchestrateRun) Kind() string { return "run.orchestrate" }

// InsertOpts makes the job unique per run and bounds retries.
func (OrchestrateRun) InsertOpts() river.InsertOpts {
	return river.InsertOpts{MaxAttempts: 5, UniqueOpts: river.UniqueOpts{ByArgs: true}}
}

// ReapRuns times out runs stuck in a working state (periodic).
type ReapRuns struct{}

// Kind names the job.
func (ReapRuns) Kind() string { return "run.reap" }

// SyncInstallation re-lists a GitHub installation's repositories.
type SyncInstallation struct {
	OrgID          uuid.UUID `json:"org_id"`
	InstallationID uuid.UUID `json:"installation_id"`
}

// Kind names the job. It is not unique: River's unique jobs also block
// inserts while one runs, which would drop a change made during a sync.
// Syncs are idempotent and cheap.
func (SyncInstallation) Kind() string { return "github.sync" }

// SyncAllInstallations enqueues a SyncInstallation for every active
// installation (periodic), catching webhooks GitHub never delivered.
type SyncAllInstallations struct{}

// Kind names the job.
func (SyncAllInstallations) Kind() string { return "github.sync_all" }

// Cleanup deletes expired sessions, sign-in tokens, old webhook delivery IDs
// and old rate-limit windows (periodic).
type Cleanup struct{}

// Kind names the job.
func (Cleanup) Kind() string { return "maintenance.cleanup" }

// Retention deletes runs older than their org's plan keeps them, with their
// artifacts' objects, and uploads never completed (periodic, daily).
type Retention struct{}

// Kind names the job.
func (Retention) Kind() string { return "maintenance.retention" }

// ReportRun syncs a run's GitHub Check Run, and for a finished pull request
// run the PR's summary comment, with the run's current state. It is enqueued
// on every state change; like SyncInstallation it is not unique, and the
// worker serializes reports of one run.
type ReportRun struct {
	OrgID uuid.UUID `json:"org_id"`
	RunID uuid.UUID `json:"run_id"`
}

// Kind names the job.
func (ReportRun) Kind() string { return "github.report" }

// TriageRun triages a run's findings and concludes it (checklist 4.8).
// orchestrator.Transition enqueues it whenever a run enters triaging.
type TriageRun struct {
	OrgID uuid.UUID `json:"org_id"`
	RunID uuid.UUID `json:"run_id"`
}

// Kind names the job.
func (TriageRun) Kind() string { return "run.triage" }

// InsertOpts makes the job unique per run and bounds retries. Only
// database errors fail it: model calls that fail just leave a finding
// without a suggested fix.
func (TriageRun) InsertOpts() river.InsertOpts {
	return river.InsertOpts{MaxAttempts: 10, UniqueOpts: river.UniqueOpts{ByArgs: true}}
}

// ProposeSetup proposes an august.yml for a repository (checklist 5.3).
// SetupID names the request; a newer one makes this job's result moot.
type ProposeSetup struct {
	OrgID   uuid.UUID `json:"org_id"`
	RepoID  uuid.UUID `json:"repo_id"`
	SetupID uuid.UUID `json:"setup_id"`
}

// Kind names the job.
func (ProposeSetup) Kind() string { return "repo.setup" }

// InsertOpts gives up soon: a person is waiting, and can start over.
func (ProposeSetup) InsertOpts() river.InsertOpts { return river.InsertOpts{MaxAttempts: 3} }

// SendMagicLink creates a sign-in token for Email and emails the link. The
// worker creates the token, so the raw token never sits in the job table.
type SendMagicLink struct {
	Email string `json:"email"`
}

// Kind names the job.
func (SendMagicLink) Kind() string { return "auth.magic_link" }

// InsertOpts gives up after a few attempts: a link that arrives an hour
// late only confuses.
func (SendMagicLink) InsertOpts() river.InsertOpts { return river.InsertOpts{MaxAttempts: 5} }

// SendInvite creates an invite's token and emails the link. As with
// SendMagicLink, the worker creates the token so it never sits in the job table.
type SendInvite struct {
	OrgID    uuid.UUID `json:"org_id"`
	InviteID uuid.UUID `json:"invite_id"`
}

// Kind names the job.
func (SendInvite) Kind() string { return "org.invite_email" }

// InsertOpts bounds retries.
func (SendInvite) InsertOpts() river.InsertOpts { return river.InsertOpts{MaxAttempts: 10} }

// Enqueuer inserts jobs inside a transaction, so a job exists exactly when
// the rows it acts on were committed.
type Enqueuer interface {
	Enqueue(ctx context.Context, tx *store.Tx, args river.JobArgs) error
}

// Client is a River client.
type Client struct {
	river *river.Client[pgx.Tx]
	log   *slog.Logger
}

// NewInserter returns a client that only inserts jobs (the API process).
func NewInserter(s *store.Store, log *slog.Logger) (*Client, error) {
	return newClient(s, log, &river.Config{Logger: log})
}

// maxWorkers bounds concurrent jobs per worker process.
const maxWorkers = 20

// NewWorker returns a client that also works jobs (the worker process).
func NewWorker(s *store.Store, log *slog.Logger, workers *river.Workers, periodic []*river.PeriodicJob) (*Client, error) {
	return newClient(s, log, &river.Config{
		Logger:       log,
		Queues:       map[string]river.QueueConfig{river.QueueDefault: {MaxWorkers: maxWorkers}},
		Workers:      workers,
		PeriodicJobs: periodic,
	})
}

func newClient(s *store.Store, log *slog.Logger, cfg *river.Config) (*Client, error) {
	c, err := river.NewClient(s.RiverDriver(), cfg)
	if err != nil {
		return nil, fmt.Errorf("river client: %w", err)
	}
	return &Client{river: c, log: log}, nil
}

// Enqueue inserts a job in tx.
func (c *Client) Enqueue(ctx context.Context, tx *store.Tx, args river.JobArgs) error {
	if _, err := c.river.InsertTx(ctx, tx.Pgx(), args, nil); err != nil {
		return fmt.Errorf("enqueue %s: %w", args.Kind(), err)
	}
	return nil
}

// stopTimeout bounds how long running jobs get to finish on shutdown before
// they are cancelled (they are retried later).
const stopTimeout = 20 * time.Second

// Run works jobs until ctx is canceled, then stops gracefully.
func (c *Client) Run(ctx context.Context) error {
	if err := c.river.Start(ctx); err != nil {
		return fmt.Errorf("start river: %w", err)
	}
	<-ctx.Done()
	stopCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), stopTimeout)
	defer cancel()
	if err := c.river.Stop(stopCtx); err != nil {
		c.log.Warn("jobs did not finish before shutdown; cancelling them", slog.Any("error", err))
		if err := c.river.StopAndCancel(context.WithoutCancel(ctx)); err != nil {
			return fmt.Errorf("stop river: %w", err)
		}
	}
	return nil
}
