package auth

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/august-dev/august/backend/internal/github"
	"github.com/august-dev/august/backend/internal/httpx"
	"github.com/august-dev/august/backend/internal/store"
)

// oauthCookieTTL bounds how long a user may take on GitHub's consent page.
const oauthCookieTTL = 10 * time.Minute

// GitHub sign-in errors.
var (
	// ErrGitHubDisabled means GitHub sign-in is not configured.
	ErrGitHubDisabled = errors.New("github sign-in is not configured")
	// ErrGitHubLogin covers every failed callback: a bad state, a denied
	// consent, a failed exchange, or no verified primary email.
	ErrGitHubLogin = errors.New("github sign-in failed")
)

// githubLogin is the OAuth flow and API client for sign-in.
type githubLogin struct {
	oauth *github.OAuth
	api   *github.Client
}

// GitHubEnabled reports whether GitHub sign-in is configured.
func (s *Service) GitHubEnabled() bool { return s.github != nil }

// StartGitHub returns GitHub's authorize URL and the state cookie to set.
// returnTo is where the dashboard lands after sign-in; anything but a local
// path becomes "/", so the redirect cannot be pointed at another site.
func (s *Service) StartGitHub(returnTo string) (string, *http.Cookie, error) {
	if s.github == nil {
		return "", nil, ErrGitHubDisabled
	}
	authURL, value, err := s.github.oauth.Start(SafeReturnTo(returnTo))
	if err != nil {
		return "", nil, err
	}
	return authURL, OAuthStateCookie(value), nil
}

// FinishGitHub completes the callback: it checks state against the cookie,
// exchanges the code (with the PKCE verifier), reads the user's verified
// primary email and starts a session. It returns the session cookie and the
// dashboard path to land on.
func (s *Service) FinishGitHub(ctx context.Context, code, state, stateCookie string, c Client) (*http.Cookie, string, error) {
	if s.github == nil {
		return nil, "", ErrGitHubDisabled
	}
	var returnTo string
	token, err := s.github.oauth.Finish(ctx, stateCookie, state, code, &returnTo)
	if err != nil {
		return nil, "", fmt.Errorf("%w: %w", ErrGitHubLogin, err)
	}
	gu, err := s.githubProfile(ctx, token)
	if err != nil {
		return nil, "", err
	}
	user, err := s.githubUser(ctx, gu)
	if err != nil {
		return nil, "", err
	}
	session, err := s.startSession(ctx, user.ID, c)
	return session, SafeReturnTo(returnTo), err
}

// githubUser finds the user for a GitHub account: by GitHub ID first (the
// account may have changed its email), else by verified email, linking it.
func (s *Service) githubUser(ctx context.Context, gu profile) (store.User, error) {
	user, err := s.store.GetUserByGithubID(ctx, &gu.ID)
	if err == nil {
		return user, nil
	}
	if !errors.Is(err, store.ErrNotFound) {
		return store.User{}, fmt.Errorf("find github user: %w", err)
	}
	user, err = s.store.UpsertGithubUser(ctx, store.UpsertGithubUserParams{
		Email: gu.Email, Name: gu.Name, AvatarUrl: gu.AvatarURL, GithubUserID: &gu.ID,
	})
	if err != nil {
		return store.User{}, fmt.Errorf("upsert github user: %w", err)
	}
	return user, nil
}

// profile is what sign-in needs from GitHub.
type profile struct {
	ID        int64
	Name      string
	AvatarURL *string
	Email     string // verified primary email
}

// githubProfile reads the profile and verified primary email for a user token.
func (s *Service) githubProfile(ctx context.Context, token string) (profile, error) {
	u, err := s.github.api.User(ctx, token)
	if err != nil {
		return profile{}, fmt.Errorf("%w: %w", ErrGitHubLogin, err)
	}
	emails, err := s.github.api.Emails(ctx, token)
	if err != nil {
		return profile{}, fmt.Errorf("%w: %w", ErrGitHubLogin, err)
	}
	p := profile{ID: u.ID, Name: u.Name}
	if p.Name == "" {
		p.Name = u.Login
	}
	if u.AvatarURL != "" {
		p.AvatarURL = &u.AvatarURL
	}
	for _, e := range emails {
		if e.Primary && e.Verified {
			if p.Email, _ = normalizeEmail(e.Email); p.Email != "" {
				break
			}
		}
	}
	if u.ID == 0 || p.Email == "" {
		return profile{}, fmt.Errorf("%w: no verified primary email", ErrGitHubLogin)
	}
	return p, nil
}

// OAuthStateCookie holds a GitHub flow's state between redirect and callback.
func OAuthStateCookie(value string) *http.Cookie {
	return httpx.Cookie(OAuthCookie, value, oauthCookieTTL)
}

// ClearOAuthCookie returns a cookie that deletes the OAuth state cookie.
func ClearOAuthCookie() *http.Cookie { return httpx.Cookie(OAuthCookie, "", -1) }

// LoginErrorURL is where a failed GitHub sign-in lands.
func (s *Service) LoginErrorURL() string { return s.DashboardURL("/login?error=github") }

// DashboardURL returns the absolute dashboard URL for a local path (which may
// carry a query), e.g. one returned by FinishGitHub. The dashboard serves the
// API under /api, so API callbacks are dashboard URLs too.
func (s *Service) DashboardURL(path string) string {
	return strings.TrimRight(s.publicURL.String(), "/") + path
}

// SafeReturnTo keeps a same-site path ("/acme/runs?x=1") and turns anything
// else, including "//evil.com" and "/\evil.com", into "/".
func SafeReturnTo(p string) string {
	if !strings.HasPrefix(p, "/") || strings.HasPrefix(p, "//") || strings.HasPrefix(p, "/\\") ||
		strings.ContainsAny(p, "\r\n\t") || len(p) > 512 {
		return "/"
	}
	return p
}
