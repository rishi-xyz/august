package githubapp

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"

	"github.com/august-dev/august/backend/internal/github"
	"github.com/august-dev/august/backend/internal/orchestrator"
	"github.com/august-dev/august/backend/internal/rbac"
	"github.com/august-dev/august/backend/internal/store"
)

// Manual run errors.
var (
	ErrNoRepo       = errors.New("no such repository")
	ErrRepoInactive = errors.New("runs are off for this repository, or its GitHub connection is suspended or removed")
	ErrNoBranch     = errors.New("no such branch")
)

// StartRun queues a manual run of repoID at the head of branch (the default
// branch when empty). The caller has rbac.OperateRuns in a's org.
func (s *Service) StartRun(ctx context.Context, a rbac.Access, repoID uuid.UUID, branch string) (store.Run, error) {
	if s.app == nil {
		return store.Run{}, ErrDisabled
	}
	repo, err := s.store.GetRepo(ctx, store.GetRepoParams{OrgID: a.Org.ID, ID: repoID})
	if errors.Is(err, store.ErrNotFound) {
		return store.Run{}, ErrNoRepo
	}
	if err != nil {
		return store.Run{}, fmt.Errorf("load repo: %w", err)
	}
	inst, err := s.store.GetInstallation(ctx, store.GetInstallationParams{OrgID: a.Org.ID, ID: repo.InstallationID})
	if err != nil {
		return store.Run{}, fmt.Errorf("load installation: %w", err)
	}
	if !repo.Enabled || repo.RemovedAt != nil || inst.SuspendedAt != nil || inst.DeletedAt != nil {
		return store.Run{}, ErrRepoInactive
	}
	if branch == "" {
		branch = repo.DefaultBranch
	}
	gh, err := s.app.Install(ctx, inst.GithubInstallationID)
	if err != nil {
		return store.Run{}, fmt.Errorf("act as installation: %w", err)
	}
	sha, err := gh.BranchHead(ctx, repo.FullName, branch)
	if errors.Is(err, github.ErrNotFound) {
		return store.Run{}, ErrNoBranch
	}
	if err != nil {
		return store.Run{}, fmt.Errorf("read branch head: %w", err)
	}
	var run store.Run
	err = s.store.WithTx(ctx, func(tx *store.Tx) error {
		run, err = orchestrator.CreateRun(ctx, tx, s.jobs, store.CreateRunParams{
			OrgID: a.Org.ID, RepoID: repo.ID, Trigger: store.RunTriggerManual, HeadSha: sha, Branch: branch, Mode: store.RunModeCloud,
		})
		return err
	})
	return run, err
}
