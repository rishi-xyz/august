package githubapp

import (
	"context"
	"errors"
	"fmt"
	"net/url"

	"github.com/google/uuid"
	"github.com/riverqueue/river"

	"github.com/august-dev/august/backend/internal/github"
	"github.com/august-dev/august/backend/internal/jobs"
	"github.com/august-dev/august/backend/internal/orchestrator"
	"github.com/august-dev/august/backend/internal/store"
)

// ReportWorker works jobs.ReportRun.
type ReportWorker struct {
	river.WorkerDefaults[jobs.ReportRun]
	Service *Service
}

// Work runs one job.
func (w *ReportWorker) Work(ctx context.Context, job *river.Job[jobs.ReportRun]) error {
	return w.Service.Report(ctx, job.Args.OrgID, job.Args.RunID)
}

// Report makes GitHub show the run's current state: its Check Run, and for
// the newest finished run of a pull request, the PR's summary comment.
// Reports of one run are serialized, and each sends the whole current
// state, so retries and reordered jobs converge. A dry run is not reported:
// it tried a proposed august.yml, and says nothing about the commit.
func (s *Service) Report(ctx context.Context, orgID, runID uuid.UUID) error {
	if s.app == nil {
		return nil
	}
	return s.store.WithTx(ctx, func(tx *store.Tx) error {
		if err := tx.LockRunReport(ctx, runID); err != nil {
			return fmt.Errorf("lock run report: %w", err)
		}
		r, err := tx.GetRunReport(ctx, store.GetRunReportParams{OrgID: orgID, ID: runID})
		if errors.Is(err, store.ErrNotFound) {
			return nil // deleted meanwhile
		}
		if err != nil {
			return fmt.Errorf("load run: %w", err)
		}
		if r.InstallationSuspendedAt != nil || r.InstallationDeletedAt != nil {
			return nil // GitHub would refuse the App
		}
		if r.Run.DryRunConfig != nil {
			return nil
		}
		findings, err := tx.ListFindingsByRun(ctx, store.ListFindingsByRunParams{OrgID: orgID, RunID: runID})
		if err != nil {
			return fmt.Errorf("load findings: %w", err)
		}
		gh, err := s.app.Install(ctx, r.GithubInstallationID)
		if err != nil {
			return fmt.Errorf("act as installation: %w", err)
		}
		sum := summary{run: r.Run, findings: findings, runURL: s.runURL(r.OrgSlug, r.Run.ID)}
		if err := s.syncComment(ctx, tx, gh, r, sum); err != nil {
			return err
		}
		return syncCheckRun(ctx, tx, gh, r, sum)
	})
}

// runURL is the run's page in the dashboard, or "" without a dashboard URL.
func (s *Service) runURL(org string, run uuid.UUID) string {
	if s.dashboard == nil {
		return ""
	}
	return s.dashboard.String() + "/" + url.PathEscape(org) + "/runs/" + run.String()
}

// syncCheckRun creates the run's Check Run, or updates it.
func syncCheckRun(ctx context.Context, tx *store.Tx, gh *github.Installed, r store.GetRunReportRow, sum summary) error {
	cr := sum.checkRun()
	if r.Run.CheckRunID != nil {
		if err := gh.UpdateCheckRun(ctx, r.RepoFullName, *r.Run.CheckRunID, cr); err != nil {
			return fmt.Errorf("update check run: %w", err)
		}
		return nil
	}
	cr.HeadSHA = r.Run.HeadSha
	id, err := gh.CreateCheckRun(ctx, r.RepoFullName, cr)
	if err != nil {
		return fmt.Errorf("create check run: %w", err)
	}
	return tx.SetRunCheckRun(ctx, store.SetRunCheckRunParams{CheckRunID: &id, OrgID: r.Run.OrgID, ID: r.Run.ID})
}

// syncComment writes the pull request's one summary comment once the PR's
// newest run finishes. A canceled run says nothing: it was superseded or
// stopped by a person. A comment someone deleted is posted again.
func (s *Service) syncComment(ctx context.Context, tx *store.Tx, gh *github.Installed, r store.GetRunReportRow, sum summary) error {
	run := r.Run
	if run.PrNumber == nil || !orchestrator.Finished(run.Status) || run.Status == store.RunStatusCanceled {
		return nil
	}
	latest, err := tx.LatestPRRunID(ctx, store.LatestPRRunIDParams{OrgID: run.OrgID, RepoID: run.RepoID, PrNumber: run.PrNumber})
	if err != nil {
		return fmt.Errorf("find newest PR run: %w", err)
	}
	if latest != run.ID {
		return nil // a newer run will report
	}
	if err := tx.LockPRComment(ctx, store.LockPRCommentParams{RepoID: run.RepoID, PrNumber: *run.PrNumber}); err != nil {
		return fmt.Errorf("lock PR comment: %w", err)
	}
	id, err := tx.PRCommentID(ctx, store.PRCommentIDParams{OrgID: run.OrgID, RepoID: run.RepoID, PrNumber: run.PrNumber})
	found := err == nil
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		return fmt.Errorf("find PR comment: %w", err)
	}
	body := sum.comment()
	if found {
		err := gh.UpdateComment(ctx, r.RepoFullName, id, body)
		if err != nil && !errors.Is(err, github.ErrNotFound) {
			return fmt.Errorf("update PR comment: %w", err)
		}
		found = err == nil
	}
	if !found {
		if id, err = gh.CreateComment(ctx, r.RepoFullName, *run.PrNumber, body); err != nil {
			return fmt.Errorf("post PR comment: %w", err)
		}
	}
	return tx.SetRunComment(ctx, store.SetRunCommentParams{CommentID: &id, OrgID: run.OrgID, ID: run.ID})
}
