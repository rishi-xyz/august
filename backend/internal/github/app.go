package github

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// App authenticates as a GitHub App: a short-lived JWT signed with the App's
// private key, exchanged for installation tokens. The key never leaves the
// control plane (.docs/03-architecture/github-integration.md#tokens).
type App struct {
	id     int64
	slug   string
	key    *rsa.PrivateKey
	web    string
	client *Client
	now    func() time.Time
}

// NewApp returns an App. webURL is where users install it (https://github.com).
func NewApp(id int64, slug string, key *rsa.PrivateKey, webURL *url.URL, c *Client) *App {
	return &App{id: id, slug: slug, key: key, web: strings.TrimRight(webURL.String(), "/"), client: c, now: time.Now}
}

// InstallURL is GitHub's page for installing the App; GitHub passes state
// back to the App's setup URL.
func (a *App) InstallURL(state string) string {
	return fmt.Sprintf("%s/apps/%s/installations/new?state=%s", a.web, url.PathEscape(a.slug), url.QueryEscape(state))
}

// jwtTTL stays under GitHub's 10-minute maximum; iat is backdated for clock skew.
const (
	jwtTTL  = 9 * time.Minute
	jwtSkew = time.Minute
)

// jwt returns a signed RS256 JWT identifying the App.
func (a *App) jwt() (string, error) {
	now := a.now()
	claims, err := json.Marshal(map[string]any{
		"iat": now.Add(-jwtSkew).Unix(),
		"exp": now.Add(jwtTTL).Unix(),
		"iss": strconv.FormatInt(a.id, 10),
	})
	if err != nil {
		return "", fmt.Errorf("github: encode jwt: %w", err)
	}
	enc := base64.RawURLEncoding
	signing := enc.EncodeToString([]byte(`{"alg":"RS256","typ":"JWT"}`)) + "." + enc.EncodeToString(claims)
	sum := sha256.Sum256([]byte(signing))
	sig, err := rsa.SignPKCS1v15(rand.Reader, a.key, crypto.SHA256, sum[:])
	if err != nil {
		return "", fmt.Errorf("github: sign jwt: %w", err)
	}
	return signing + "." + enc.EncodeToString(sig), nil
}

// Installation is an installation of the App on a user or organization account.
type Installation struct {
	ID      int64 `json:"id"`
	Account struct {
		Login string `json:"login"`
	} `json:"account"`
}

// Installation reads one installation of the App.
func (a *App) Installation(ctx context.Context, id int64) (Installation, error) {
	jwt, err := a.jwt()
	if err != nil {
		return Installation{}, err
	}
	var inst Installation
	err = a.client.do(ctx, http.MethodGet, jwt, fmt.Sprintf("/app/installations/%d", id), nil, &inst)
	return inst, err
}

// InstallationToken is a token acting as one installation (1 hour at most).
type InstallationToken struct {
	Token     string    `json:"token"`
	ExpiresAt time.Time `json:"expires_at"`
}

// InstallationToken mints a token for an installation with the App's full
// permissions. Tokens handed to a sandbox must be narrowed to one repository
// and read-only contents (phase 3).
func (a *App) InstallationToken(ctx context.Context, installationID int64) (InstallationToken, error) {
	jwt, err := a.jwt()
	if err != nil {
		return InstallationToken{}, err
	}
	var tok InstallationToken
	err = a.client.do(ctx, http.MethodPost, jwt, fmt.Sprintf("/app/installations/%d/access_tokens", installationID), struct{}{}, &tok)
	return tok, err
}

// Repo is a repository as GitHub describes it.
type Repo struct {
	ID            int64  `json:"id"`
	FullName      string `json:"full_name"`
	DefaultBranch string `json:"default_branch"`
}

// InstallationRepos lists every repository the installation can access.
func (a *App) InstallationRepos(ctx context.Context, installationID int64) ([]Repo, error) {
	tok, err := a.InstallationToken(ctx, installationID)
	if err != nil {
		return nil, err
	}
	return list[Repo](ctx, a.client, tok.Token, "/installation/repositories", "repositories")
}

// BranchHead returns the commit SHA at the tip of a branch of repo
// ("owner/name"), read as the installation.
func (a *App) BranchHead(ctx context.Context, installationID int64, repo, branch string) (string, error) {
	tok, err := a.InstallationToken(ctx, installationID)
	if err != nil {
		return "", err
	}
	var b struct {
		Commit struct {
			SHA string `json:"sha"`
		} `json:"commit"`
	}
	owner, name, _ := strings.Cut(repo, "/")
	path := fmt.Sprintf("/repos/%s/%s/branches/%s", url.PathEscape(owner), url.PathEscape(name), url.PathEscape(branch))
	if err := a.client.do(ctx, http.MethodGet, tok.Token, path, nil, &b); err != nil {
		return "", err
	}
	return b.Commit.SHA, nil
}
