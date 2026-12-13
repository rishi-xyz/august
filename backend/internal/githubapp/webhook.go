package githubapp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"

	"github.com/google/uuid"

	"github.com/august-dev/august/backend/internal/github"
	"github.com/august-dev/august/backend/internal/jobs"
	"github.com/august-dev/august/backend/internal/orchestrator"
	"github.com/august-dev/august/backend/internal/store"
)

// Webhook errors the API maps to 4xx answers; anything else is a 500.
var (
	ErrBadSignature = errors.New("invalid webhook signature")
	ErrBadWebhook   = errors.New("malformed webhook")
)

// zeroSHA is the "after" of a push that deleted a branch.
const zeroSHA = "0000000000000000000000000000000000000000"

// HandleWebhook verifies and processes one delivery. A delivery seen before
// is a no-op: its ID is recorded in the same transaction as its effects, so
// a delivery that failed can be redelivered.
func (s *Service) HandleWebhook(ctx context.Context, event, delivery, signature string, body []byte) error {
	if s.app == nil {
		return ErrDisabled
	}
	if !github.ValidSignature(s.secret, body, signature) {
		return ErrBadSignature
	}
	if event == "" || delivery == "" {
		return fmt.Errorf("%w: missing %s or %s", ErrBadWebhook, github.EventHeader, github.DeliveryHeader)
	}
	log := s.log.With("event", event, "delivery", delivery)
	return s.store.WithTx(ctx, func(q *store.Tx) error {
		_, err := q.RecordDelivery(ctx, store.RecordDeliveryParams{DeliveryID: delivery, Event: event})
		if errors.Is(err, store.ErrNotFound) {
			log.InfoContext(ctx, "webhook already processed")
			return nil
		}
		if err != nil {
			return fmt.Errorf("record delivery: %w", err)
		}
		switch event {
		case "installation":
			return handle(ctx, q, log, body, s.onInstallation)
		case "installation_repositories":
			return handle(ctx, q, log, body, s.onInstallationRepositories)
		case "push":
			return handle(ctx, q, log, body, s.onPush)
		case "pull_request":
			return handle(ctx, q, log, body, s.onPullRequest)
		case "check_run":
			return handle(ctx, q, log, body, s.onCheckRun)
		case "check_suite":
			return handle(ctx, q, log, body, s.onCheckSuite)
		}
		return nil // ping and events we do not subscribe to
	})
}

// handle decodes body into E and calls fn.
func handle[E any](ctx context.Context, q *store.Tx, log *slog.Logger, body []byte, fn func(context.Context, *store.Tx, *slog.Logger, E) error) error {
	var e E
	if err := json.Unmarshal(body, &e); err != nil {
		return fmt.Errorf("%w: %w", ErrBadWebhook, err)
	}
	return fn(ctx, q, log, e)
}

// installation looks up a connected installation; ok is false for one no org
// has claimed (GitHub sends "created" before the user finishes the flow).
func installation(ctx context.Context, q *store.Tx, id int64) (store.GithubInstallation, bool, error) {
	inst, err := q.GetInstallationByGithubID(ctx, id)
	if errors.Is(err, store.ErrNotFound) {
		return inst, false, nil
	}
	if err != nil {
		return inst, false, fmt.Errorf("load installation: %w", err)
	}
	return inst, inst.DeletedAt == nil, nil
}

func (s *Service) onInstallation(ctx context.Context, q *store.Tx, log *slog.Logger, e github.InstallationEvent) error {
	inst, ok, err := installation(ctx, q, e.Installation.ID)
	if err != nil || !ok {
		return err
	}
	log.InfoContext(ctx, "github installation changed", "action", e.Action, "installation", e.Installation.ID)
	switch e.Action {
	case "deleted":
		return markDeleted(ctx, q, inst)
	case "suspend", "unsuspend":
		return q.SetInstallationSuspended(ctx, store.SetInstallationSuspendedParams{ID: inst.ID, Suspended: e.Action == "suspend"})
	}
	return nil
}

// markDeleted records that an installation is gone from GitHub, with all its repositories.
func markDeleted(ctx context.Context, q *store.Tx, inst store.GithubInstallation) error {
	if err := q.MarkInstallationDeleted(ctx, inst.ID); err != nil {
		return fmt.Errorf("mark installation deleted: %w", err)
	}
	return q.MarkReposRemoved(ctx, store.MarkReposRemovedParams{OrgID: inst.OrgID, InstallationID: inst.ID, Keep: []int64{}})
}

func (s *Service) onInstallationRepositories(ctx context.Context, q *store.Tx, _ *slog.Logger, e github.InstallationRepositoriesEvent) error {
	inst, ok, err := installation(ctx, q, e.Installation.ID)
	if err != nil || !ok {
		return err
	}
	// The payload lacks default branches, so re-list in a job instead of
	// applying it; the job calls GitHub outside this request.
	return s.jobs.Enqueue(ctx, q, jobs.SyncInstallation{OrgID: inst.OrgID, InstallationID: inst.ID})
}

// onPush starts a baseline run for a push to the default branch.
func (s *Service) onPush(ctx context.Context, q *store.Tx, log *slog.Logger, e github.PushEvent) error {
	branch, ok := strings.CutPrefix(e.Ref, "refs/heads/")
	if !ok || e.Deleted || e.After == zeroSHA || branch != e.Repository.DefaultBranch {
		return nil
	}
	return s.createRun(ctx, q, log, e.Repository.ID, e.Installation.ID, store.CreateRunParams{
		Trigger: store.RunTriggerPush, HeadSha: e.After, Branch: branch,
	})
}

// prActions are the pull request actions that start a run.
var prActions = map[string]bool{"opened": true, "synchronize": true, "reopened": true, "ready_for_review": true}

// onPullRequest starts a run for new code on a non-draft pull request.
func (s *Service) onPullRequest(ctx context.Context, q *store.Tx, log *slog.Logger, e github.PullRequestEvent) error {
	if !prActions[e.Action] || e.PullRequest.Draft {
		return nil
	}
	pr, base := e.Number, e.PullRequest.Base.SHA
	return s.createRun(ctx, q, log, e.Repository.ID, e.Installation.ID, store.CreateRunParams{
		Trigger: store.RunTriggerPullRequest, PrNumber: &pr, HeadSha: e.PullRequest.Head.SHA, BaseSha: &base,
		Branch: e.PullRequest.Head.Ref, FromFork: e.FromFork(),
	})
}

// onCheckRun reruns a run when someone presses "Re-run" on its Check Run.
func (s *Service) onCheckRun(ctx context.Context, q *store.Tx, log *slog.Logger, e github.CheckRunEvent) error {
	if e.Action != "rerequested" {
		return nil
	}
	id, err := uuid.Parse(e.CheckRun.ExternalID)
	if err != nil {
		return nil // not one of ours
	}
	repo, ok, err := activeRepo(ctx, q, log, e.Repository.ID, e.Installation.ID)
	if err != nil || !ok {
		return err
	}
	orig, err := q.GetRun(ctx, store.GetRunParams{OrgID: repo.OrgID, ID: id})
	if errors.Is(err, store.ErrNotFound) || (err == nil && orig.RepoID != repo.ID) {
		log.InfoContext(ctx, "rerun of an unknown run ignored", "external_id", e.CheckRun.ExternalID)
		return nil
	}
	if err != nil {
		return fmt.Errorf("load run: %w", err)
	}
	return s.rerun(ctx, q, log, repo, orig)
}

// onCheckSuite reruns a commit's newest run on "Re-run all checks".
func (s *Service) onCheckSuite(ctx context.Context, q *store.Tx, log *slog.Logger, e github.CheckSuiteEvent) error {
	if e.Action != "rerequested" {
		return nil
	}
	repo, ok, err := activeRepo(ctx, q, log, e.Repository.ID, e.Installation.ID)
	if err != nil || !ok {
		return err
	}
	orig, err := q.LatestRunForSHA(ctx, store.LatestRunForSHAParams{OrgID: repo.OrgID, RepoID: repo.ID, HeadSha: e.CheckSuite.HeadSHA})
	if errors.Is(err, store.ErrNotFound) {
		log.InfoContext(ctx, "rerun of a commit August never ran ignored", "sha", e.CheckSuite.HeadSHA)
		return nil
	}
	if err != nil {
		return fmt.Errorf("load run: %w", err)
	}
	return s.rerun(ctx, q, log, repo, orig)
}

// rerun queues a new run of the same code, for the same reason, as orig.
func (s *Service) rerun(ctx context.Context, q *store.Tx, log *slog.Logger, repo store.Repo, orig store.Run) error {
	return s.queueRun(ctx, q, log, repo, store.CreateRunParams{
		Trigger: orig.Trigger, PrNumber: orig.PrNumber, HeadSha: orig.HeadSha, BaseSha: orig.BaseSha,
		Branch: orig.Branch, FromFork: orig.FromFork,
	})
}

// activeRepo finds the connected, enabled repository a webhook is about; ok
// is false for any other repository, whose events are ignored.
func activeRepo(ctx context.Context, q *store.Tx, log *slog.Logger, githubRepoID, installationID int64) (store.Repo, bool, error) {
	repo, err := q.GetActiveRepo(ctx, store.GetActiveRepoParams{GithubRepoID: githubRepoID, GithubInstallationID: installationID})
	if errors.Is(err, store.ErrNotFound) {
		log.InfoContext(ctx, "webhook for an inactive repository ignored", "github_repo_id", githubRepoID)
		return repo, false, nil
	}
	if err != nil {
		return repo, false, fmt.Errorf("load repo: %w", err)
	}
	return repo, true, nil
}

// createRun queues a cloud run for an active repository; events for other
// repositories are ignored.
func (s *Service) createRun(ctx context.Context, q *store.Tx, log *slog.Logger, githubRepoID, installationID int64, p store.CreateRunParams) error {
	repo, ok, err := activeRepo(ctx, q, log, githubRepoID, installationID)
	if err != nil || !ok {
		return err
	}
	return s.queueRun(ctx, q, log, repo, p)
}

// queueRun creates a cloud run of repo through the orchestrator.
func (s *Service) queueRun(ctx context.Context, q *store.Tx, log *slog.Logger, repo store.Repo, p store.CreateRunParams) error {
	p.OrgID, p.RepoID, p.Mode = repo.OrgID, repo.ID, store.RunModeCloud
	run, err := orchestrator.CreateRun(ctx, q, s.jobs, p)
	if store.IsCheckViolation(err) {
		return fmt.Errorf("%w: %w", ErrBadWebhook, err)
	}
	if err != nil {
		return fmt.Errorf("create run: %w", err)
	}
	log.InfoContext(ctx, "run created", "run", run.ID, "repo", repo.FullName, "trigger", run.Trigger, "sha", run.HeadSha)
	return nil
}
