package auth

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"golang.org/x/oauth2"

	"github.com/august-dev/august/backend/internal/config"
	"github.com/august-dev/august/backend/internal/store"
)

// oauthCookieTTL bounds how long a user may take on GitHub's consent page.
const oauthCookieTTL = 10 * time.Minute

// maxGitHubBody caps how much of a GitHub API response is read.
const maxGitHubBody = 1 << 20

// GitHub sign-in errors.
var (
	// ErrGitHubDisabled means GitHub sign-in is not configured.
	ErrGitHubDisabled = errors.New("github sign-in is not configured")
	// ErrGitHubLogin covers every failed callback: a bad state, a denied
	// consent, a failed exchange, or no verified primary email.
	ErrGitHubLogin = errors.New("github sign-in failed")
)

// github holds the OAuth app and the API client.
type github struct {
	oauth  *oauth2.Config
	apiURL string
	client *http.Client
}

func newGitHub(cfg *config.GitHubOAuth, client *http.Client, redirectURL string) *github {
	web := strings.TrimRight(cfg.WebURL.String(), "/")
	return &github{
		oauth: &oauth2.Config{
			ClientID: cfg.ClientID, ClientSecret: cfg.ClientSecret, RedirectURL: redirectURL,
			Scopes: []string{"read:user", "user:email"},
			Endpoint: oauth2.Endpoint{
				AuthURL: web + "/login/oauth/authorize", TokenURL: web + "/login/oauth/access_token",
				AuthStyle: oauth2.AuthStyleInParams,
			},
		},
		apiURL: strings.TrimRight(cfg.APIURL.String(), "/"),
		client: client,
	}
}

// oauthState is stored in OAuthCookie between the start and the callback.
type oauthState struct {
	State    string `json:"s"`
	Verifier string `json:"v"`
	ReturnTo string `json:"r"`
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
	st := oauthState{State: rand.Text(), Verifier: oauth2.GenerateVerifier(), ReturnTo: safeReturnTo(returnTo)}
	raw, err := json.Marshal(st)
	if err != nil {
		return "", nil, fmt.Errorf("encode oauth state: %w", err)
	}
	authURL := s.github.oauth.AuthCodeURL(st.State, oauth2.S256ChallengeOption(st.Verifier))
	return authURL, cookie(OAuthCookie, base64.RawURLEncoding.EncodeToString(raw), oauthCookieTTL), nil
}

// FinishGitHub completes the callback: it checks state against the cookie,
// exchanges the code (with the PKCE verifier), reads the user's verified
// primary email and starts a session. It returns the session cookie and the
// dashboard path to land on.
func (s *Service) FinishGitHub(ctx context.Context, code, state, stateCookie string, c Client) (*http.Cookie, string, error) {
	if s.github == nil {
		return nil, "", ErrGitHubDisabled
	}
	var st oauthState
	raw, err := base64.RawURLEncoding.DecodeString(stateCookie)
	if err != nil || json.Unmarshal(raw, &st) != nil || st.State == "" || state != st.State || code == "" {
		return nil, "", fmt.Errorf("%w: state mismatch", ErrGitHubLogin)
	}
	tok, err := s.github.oauth.Exchange(context.WithValue(ctx, oauth2.HTTPClient, s.github.client), code, oauth2.VerifierOption(st.Verifier))
	if err != nil {
		return nil, "", fmt.Errorf("%w: exchange code: %w", ErrGitHubLogin, err)
	}
	gu, err := s.github.user(ctx, tok.AccessToken)
	if err != nil {
		return nil, "", err
	}
	user, err := s.githubUser(ctx, gu)
	if err != nil {
		return nil, "", err
	}
	session, err := s.startSession(ctx, user.ID, c)
	return session, st.ReturnTo, err
}

// githubUser finds the user for a GitHub account: by GitHub ID first (the
// account may have changed its email), else by verified email, linking it.
func (s *Service) githubUser(ctx context.Context, gu githubProfile) (store.User, error) {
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

// githubProfile is what sign-in needs from GitHub.
type githubProfile struct {
	ID        int64
	Name      string
	AvatarURL *string
	Email     string // verified primary email
}

// user reads the profile and verified primary email for an access token.
func (g *github) user(ctx context.Context, accessToken string) (githubProfile, error) {
	var u struct {
		ID        int64  `json:"id"`
		Login     string `json:"login"`
		Name      string `json:"name"`
		AvatarURL string `json:"avatar_url"`
	}
	if err := g.get(ctx, accessToken, "/user", &u); err != nil {
		return githubProfile{}, err
	}
	var emails []struct {
		Email    string `json:"email"`
		Primary  bool   `json:"primary"`
		Verified bool   `json:"verified"`
	}
	if err := g.get(ctx, accessToken, "/user/emails", &emails); err != nil {
		return githubProfile{}, err
	}
	p := githubProfile{ID: u.ID, Name: u.Name}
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
		return githubProfile{}, fmt.Errorf("%w: no verified primary email", ErrGitHubLogin)
	}
	return p, nil
}

// get calls a GitHub API path and decodes the JSON response into out.
func (g *github) get(ctx context.Context, accessToken, path string, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, g.apiURL+path, nil)
	if err != nil {
		return fmt.Errorf("%w: build request: %w", ErrGitHubLogin, err)
	}
	req.Header.Set("Authorization", "Bearer "+accessToken)
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	resp, err := g.client.Do(req)
	if err != nil {
		return fmt.Errorf("%w: GET %s: %w", ErrGitHubLogin, path, err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("%w: GET %s: status %d", ErrGitHubLogin, path, resp.StatusCode)
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxGitHubBody)).Decode(out); err != nil {
		return fmt.Errorf("%w: decode %s: %w", ErrGitHubLogin, path, err)
	}
	return nil
}

// ClearOAuthCookie returns a cookie that deletes the OAuth state cookie.
func ClearOAuthCookie() *http.Cookie { return cookie(OAuthCookie, "", -1) }

// LoginErrorURL is where a failed GitHub sign-in lands.
func (s *Service) LoginErrorURL() string { return s.DashboardURL("/login?error=github") }

// DashboardURL returns the absolute dashboard URL for a local path (which may
// carry a query), e.g. one returned by FinishGitHub. The dashboard serves the
// API under /api, so API callbacks are dashboard URLs too.
func (s *Service) DashboardURL(path string) string {
	return strings.TrimRight(s.publicURL.String(), "/") + path
}

// safeReturnTo keeps a same-site path ("/acme/runs?x=1") and turns anything
// else, including "//evil.com" and "/\evil.com", into "/".
func safeReturnTo(p string) string {
	if !strings.HasPrefix(p, "/") || strings.HasPrefix(p, "//") || strings.HasPrefix(p, "/\\") ||
		strings.ContainsAny(p, "\r\n\t") || len(p) > 512 {
		return "/"
	}
	return p
}
