package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"

	"github.com/august-dev/august/backend/internal/githubapp"
	"github.com/august-dev/august/backend/internal/ratelimit"
	"github.com/august-dev/august/backend/internal/store"
)

// StartRepoSetup begins proposing an august.yml for a repository.
func (s *Server) StartRepoSetup(ctx context.Context, req StartRepoSetupRequestObject) (StartRepoSetupResponseObject, error) {
	a, userID, err := accessAndIdentity(ctx)
	if err != nil {
		return nil, err
	}
	row, err := s.Setup.Start(ctx, a.Org.ID, req.RepoId, userID)
	switch {
	case errors.Is(err, githubapp.ErrDisabled), errors.Is(err, githubapp.ErrNoRepo):
		return nil, problem(http.StatusNotFound, err.Error())
	case errors.Is(err, githubapp.ErrRepoInactive):
		return nil, problem(http.StatusConflict, "this repository's GitHub connection is suspended or removed")
	case errors.Is(err, ratelimit.ErrLimited):
		return nil, tooManyRequests(err, "too many proposals for your org; try again later")
	case err != nil:
		return nil, err
	}
	out, err := s.toRepoSetup(ctx, row)
	if err != nil {
		return nil, err
	}
	return StartRepoSetup202JSONResponse(out), nil
}

// GetRepoSetup returns a repository's latest proposal.
func (s *Server) GetRepoSetup(ctx context.Context, req GetRepoSetupRequestObject) (GetRepoSetupResponseObject, error) {
	a, err := access(ctx)
	if err != nil {
		return nil, err
	}
	row, err := s.Store.GetRepoSetup(ctx, store.GetRepoSetupParams{OrgID: a.Org.ID, RepoID: req.RepoId})
	if errors.Is(err, store.ErrNotFound) {
		return nil, problem(http.StatusNotFound, "no proposal for this repository yet")
	}
	if err != nil {
		return nil, err
	}
	out, err := s.toRepoSetup(ctx, row)
	if err != nil {
		return nil, err
	}
	return GetRepoSetup200JSONResponse(out), nil
}

// toRepoSetup maps a proposal, with its repository, to the API shape.
func (s *Server) toRepoSetup(ctx context.Context, r store.RepoSetup) (RepoSetup, error) {
	repo, err := s.Store.GetRepo(ctx, store.GetRepoParams{OrgID: r.OrgID, ID: r.RepoID})
	if err != nil {
		return RepoSetup{}, fmt.Errorf("load the setup's repository: %w", err)
	}
	page, err := s.GitHub.RepoURL(repo.FullName)
	if err != nil {
		return RepoSetup{}, err
	}
	out := RepoSetup{
		Id: r.ID, Repo: toRepo(repo), RepoUrl: page.String(), Status: SetupStatus(r.Status), Branch: r.Branch, HeadSha: r.HeadSha,
		CurrentPath: optional(r.CurrentPath), CurrentContent: optional(r.CurrentContent), Config: optional(r.Config),
		Source: SetupSource(r.Source), Warnings: r.Warnings, Secrets: r.Secrets, Error: optional(r.Error), CreatedAt: r.CreatedAt,
	}
	if err := json.Unmarshal(r.Notes, &out.Notes); err != nil {
		return RepoSetup{}, fmt.Errorf("decode the setup's notes: %w", err)
	}
	return out, nil
}
