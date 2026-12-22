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
	repo, inst, err := s.connectedRepo(ctx, a.Org.ID, repoID)
	if err != nil {
		return store.Run{}, err
	}
	if !repo.Enabled {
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

// connectedRepo loads a repository August can reach on GitHub: still in its
// installation, which is neither suspended nor deleted.
func (s *Service) connectedRepo(ctx context.Context, orgID, repoID uuid.UUID) (store.Repo, store.GithubInstallation, error) {
	fail := func(err error) (store.Repo, store.GithubInstallation, error) {
		return store.Repo{}, store.GithubInstallation{}, err
	}
	if s.app == nil {
		return fail(ErrDisabled)
	}
	repo, err := s.store.GetRepo(ctx, store.GetRepoParams{OrgID: orgID, ID: repoID})
	if errors.Is(err, store.ErrNotFound) {
		return fail(ErrNoRepo)
	}
	if err != nil {
		return fail(fmt.Errorf("load repo: %w", err))
	}
	inst, err := s.store.GetInstallation(ctx, store.GetInstallationParams{OrgID: orgID, ID: repo.InstallationID})
	if err != nil {
		return fail(fmt.Errorf("load installation: %w", err))
	}
	if repo.RemovedAt != nil || inst.SuspendedAt != nil || inst.DeletedAt != nil {
		return fail(ErrRepoInactive)
	}
	return repo, inst, nil
}

// ConnectedRepo is the org's repository, if August can read it on GitHub now
// (ErrNoRepo or ErrRepoInactive otherwise).
func (s *Service) ConnectedRepo(ctx context.Context, orgID, repoID uuid.UUID) (store.Repo, error) {
	repo, _, err := s.connectedRepo(ctx, orgID, repoID)
	return repo, err
}

// OpenBranch opens the repository's files at the head of branch, with a
// token that can only read that one repository, and returns the commit read.
func (s *Service) OpenBranch(ctx context.Context, orgID, repoID uuid.UUID, branch string) (*github.Files, string, error) {
	repo, inst, err := s.connectedRepo(ctx, orgID, repoID)
	if err != nil {
		return nil, "", err
	}
	gh, err := s.app.InstallReader(ctx, inst.GithubInstallationID, repo.GithubRepoID)
	if err != nil {
		return nil, "", fmt.Errorf("mint a read token: %w", err)
	}
	sha, err := gh.BranchHead(ctx, repo.FullName, branch)
	if errors.Is(err, github.ErrNotFound) {
		return nil, "", ErrNoBranch
	}
	if err != nil {
		return nil, "", fmt.Errorf("read branch head: %w", err)
	}
	return gh.Files(ctx, repo.FullName, sha), sha, nil
}
