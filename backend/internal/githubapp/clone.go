package githubapp

import (
	"context"
	"fmt"
	"net/url"
	"strings"

	"github.com/august-dev/august/backend/internal/store"
)

// Clone is where a run's sandbox fetches the repository from.
type Clone struct {
	// Repo is owner/name.
	Repo string
	// URL is the HTTPS URL to fetch from.
	URL string
	// Token can only read this repository's contents; "" when no App is
	// configured, and for a self-hosted run, whose runner has the checkout.
	Token string
}

// CloneSource returns run's repository with a token narrowed to reading
// that one repository: the only GitHub credential a sandbox ever gets.
func (s *Service) CloneSource(ctx context.Context, run store.Run) (Clone, error) {
	src, err := s.store.GetCloneSource(ctx, store.GetCloneSourceParams{OrgID: run.OrgID, RunID: run.ID})
	if err != nil {
		return Clone{}, fmt.Errorf("load the run's repository: %w", err)
	}
	page, err := s.RepoURL(src.FullName)
	if err != nil {
		return Clone{}, err
	}
	c := Clone{Repo: src.FullName, URL: page.String() + ".git"}
	if s.app == nil || run.Mode == store.RunModeSelfhosted {
		return c, nil
	}
	tok, err := s.app.CloneToken(ctx, src.GithubInstallationID, src.GithubRepoID)
	if err != nil {
		return Clone{}, fmt.Errorf("mint a clone token: %w", err)
	}
	c.Token = tok.Token
	return c, nil
}

// RepoURL is a repository's page on GitHub; name is owner/name.
func (s *Service) RepoURL(name string) (*url.URL, error) {
	web := &url.URL{Scheme: "https", Host: "github.com"}
	if s.web != nil {
		web = s.web
	}
	owner, repo, ok := strings.Cut(name, "/")
	if !ok {
		return nil, fmt.Errorf("repository name %q is not owner/name", name)
	}
	return web.JoinPath(url.PathEscape(owner), url.PathEscape(repo)), nil
}
