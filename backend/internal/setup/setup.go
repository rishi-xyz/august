// Package setup proposes an august.yml for a repository (checklist 5.3,
// .docs/02-product/user-flows.md#2-repo-setup-us-3-us-4): it reads a few of
// the repository's files through the GitHub App, runs the runner's own
// detection on them, asks Claude to refine the result, and stores the
// proposal for the dashboard.
//
// A proposal is text for a person to read and add to the repository
// themselves. Nothing here writes to GitHub or runs the repository's code,
// and proposing never starts a run: only a person who read the proposal can
// have it booted, in a sandbox (Service.DryRun, .docs/rules/coding/ai-safety.md).
package setup

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/riverqueue/river"

	"github.com/august-dev/august/backend/internal/gateway"
	"github.com/august-dev/august/backend/internal/githubapp"
	"github.com/august-dev/august/backend/internal/jobs"
	"github.com/august-dev/august/backend/internal/ratelimit"
	"github.com/august-dev/august/backend/internal/store"
)

// Per-org limit on proposals, which also caps what they cost: outside a run
// there is no run budget.
const (
	orgMax    = 10
	orgWindow = time.Hour
)

// Service proposes configurations.
type Service struct {
	store   *store.Store
	jobs    jobs.Enqueuer
	github  *githubapp.Service
	gateway *gateway.Service
	limit   *ratelimit.Limiter
	log     *slog.Logger
}

// Options configure a Service.
type Options struct {
	Store  *store.Store
	Jobs   jobs.Enqueuer
	GitHub *githubapp.Service
	// Gateway asks Claude to refine what detection found; without a key the
	// proposal is detection's alone.
	Gateway *gateway.Service
	Log     *slog.Logger
}

// New returns a Service.
func New(o Options) *Service {
	return &Service{
		store: o.Store, jobs: o.Jobs, github: o.GitHub, gateway: o.Gateway, log: o.Log,
		limit: ratelimit.New(o.Store, "repo-setup", orgMax, orgWindow),
	}
}

// Start begins a new proposal for a repository's default branch, replacing
// its last one. Besides githubapp's errors it returns ratelimit.ErrLimited.
func (s *Service) Start(ctx context.Context, orgID, repoID, userID uuid.UUID) (store.RepoSetup, error) {
	repo, err := s.github.ConnectedRepo(ctx, orgID, repoID)
	if err != nil {
		return store.RepoSetup{}, err
	}
	if err := s.limit.Allow(ctx, orgID.String()); err != nil {
		return store.RepoSetup{}, err
	}
	var row store.RepoSetup
	err = s.store.WithTx(ctx, func(tx *store.Tx) error {
		row, err = tx.StartRepoSetup(ctx, store.StartRepoSetupParams{
			OrgID: orgID, RepoID: repoID, RequestedBy: &userID, Branch: repo.DefaultBranch,
		})
		if err != nil {
			return fmt.Errorf("start the setup: %w", err)
		}
		return s.jobs.Enqueue(ctx, tx, jobs.ProposeSetup{OrgID: orgID, RepoID: repoID, SetupID: row.ID})
	})
	return row, err
}

// Worker works jobs.ProposeSetup.
type Worker struct {
	river.WorkerDefaults[jobs.ProposeSetup]
	Service *Service
}

// Timeout leaves room for the model call, itself bounded by runner/llm.
func (*Worker) Timeout(*river.Job[jobs.ProposeSetup]) time.Duration { return 10 * time.Minute }

// failedText is what the dashboard shows when GitHub kept failing.
const failedText = "August couldn't read the repository from GitHub. Try again in a few minutes."

// Work runs one job. A repository that cannot be read at all fails the
// proposal at once; other errors are retried, and fail it on the last try.
func (w *Worker) Work(ctx context.Context, job *river.Job[jobs.ProposeSetup]) error {
	s, a := w.Service, job.Args
	row, err := s.store.GetRepoSetup(ctx, store.GetRepoSetupParams{OrgID: a.OrgID, RepoID: a.RepoID})
	if errors.Is(err, store.ErrNotFound) || (err == nil && (row.ID != a.SetupID || row.Status != store.SetupStatusPending)) {
		return nil // replaced by a newer request, or done
	}
	if err != nil {
		return fmt.Errorf("load the setup: %w", err)
	}
	err = s.propose(ctx, row)
	switch {
	case err == nil:
		return nil
	case errors.Is(err, githubapp.ErrNoBranch):
		return s.fail(ctx, row, "The branch "+row.Branch+" doesn't exist yet. Push a first commit, then try again.")
	case errors.Is(err, githubapp.ErrNoRepo), errors.Is(err, githubapp.ErrRepoInactive), errors.Is(err, githubapp.ErrDisabled):
		return s.fail(ctx, row, "August can no longer read this repository. Check the GitHub connection.")
	case job.Attempt >= job.MaxAttempts:
		return errors.Join(err, s.fail(ctx, row, failedText))
	}
	return err
}

func (s *Service) fail(ctx context.Context, row store.RepoSetup, text string) error {
	if _, err := s.store.FailRepoSetup(ctx, store.FailRepoSetupParams{OrgID: row.OrgID, ID: row.ID, Error: text}); err != nil {
		return fmt.Errorf("store the failure: %w", err)
	}
	return nil
}

// propose reads the repository, builds the proposal and stores it. A model
// that is off, fails or answers badly leaves detection's proposal.
func (s *Service) propose(ctx context.Context, row store.RepoSetup) error {
	files, sha, err := s.github.OpenBranch(ctx, row.OrgID, row.RepoID, row.Branch)
	if err != nil {
		return err
	}
	p, err := detected(files)
	if err != nil {
		return err
	}
	in := describe(files, p)
	if err := files.Err(); err != nil {
		return fmt.Errorf("read the repository: %w", err)
	}
	refined, err := s.refine(ctx, row, in)
	switch {
	case err == nil:
		p.Config, p.Notes, p.Source = refined.Config, refined.Notes, store.SetupSourceAi
	case errors.Is(err, gateway.ErrDisabled):
		s.log.InfoContext(ctx, "setup: no model configured; proposing what detection found")
	case ctx.Err() != nil:
		return err
	default:
		s.log.WarnContext(ctx, "setup: no refined proposal", slog.String("setup_id", row.ID.String()), slog.Any("error", err))
	}
	return s.save(ctx, row, sha, p)
}

func (s *Service) save(ctx context.Context, row store.RepoSetup, sha string, p proposal) error {
	text, err := p.Config.YAML()
	if err != nil {
		return err
	}
	notes, err := json.Marshal(p.Notes)
	if err != nil {
		return fmt.Errorf("encode the notes: %w", err)
	}
	_, err = s.store.FinishRepoSetup(ctx, store.FinishRepoSetupParams{
		OrgID: row.OrgID, ID: row.ID, HeadSha: &sha, CurrentPath: p.CurrentPath, CurrentContent: p.CurrentContent,
		Config: string(text), Source: p.Source, Notes: notes, Warnings: p.warnings(), Secrets: append([]string{}, p.Config.SecretNames()...), // never NULL
	})
	if err != nil {
		return fmt.Errorf("store the proposal: %w", err)
	}
	return nil
}
