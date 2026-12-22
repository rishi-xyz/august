package testutil

import (
	"crypto"
	"crypto/hmac"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/august-dev/august/backend/internal/config"
)

// GitHubUser is the account the fake GitHub signs in.
type GitHubUser struct {
	ID        int64
	Login     string
	Name      string
	AvatarURL string
	Emails    []GitHubEmail
}

// GitHubEmail is one address on the account.
type GitHubEmail struct {
	Email    string `json:"email"`
	Primary  bool   `json:"primary"`
	Verified bool   `json:"verified"`
}

// FakeInstallation is an installation of the fake GitHub App.
type FakeInstallation struct {
	ID      int64
	Account string
	Repos   []FakeRepo
	// Users are the GitHub user IDs that can access the installation.
	Users []int64
}

// FakeRepo is a repository an installation can access.
type FakeRepo struct {
	ID            int64  `json:"id"`
	FullName      string `json:"full_name"`
	DefaultBranch string `json:"default_branch"`
	// Branches maps branch names to head SHAs.
	Branches map[string]string `json:"-"`
	// Files is the content of every branch, by path.
	Files map[string]string `json:"-"`
}

// Fake GitHub App settings.
const (
	FakeAppID         = 4242
	FakeAppSlug       = "august-test"
	FakeWebhookSecret = "webhook-secret"
	fakeUserToken     = "gho_test"
)

// FakeGitHub serves the OAuth, API and GitHub App endpoints that August
// uses. It checks client credentials, PKCE verifiers and App JWTs like the
// real service.
type FakeGitHub struct {
	URL          string // web and API base URL
	ClientID     string
	ClientSecret string

	mu            sync.Mutex
	user          GitHubUser
	codes         map[string]string // code → PKCE challenge
	tokens        map[string]bool   // issued user access tokens
	appKey        *rsa.PrivateKey   // nil until EnableApp
	installations map[int64]FakeInstallation
	instTokens    map[string]int64 // installation token → installation ID
	scopes        map[string]FakeTokenScope
	checkRuns     map[int64]*FakeCheckRun
	comments      map[int64]*FakeComment
	lastID        int64
	failTrees     bool
}

// NewFakeGitHub starts a fake GitHub that signs in user; it stops with the test.
func NewFakeGitHub(t testing.TB, user GitHubUser) *FakeGitHub {
	t.Helper()
	g := &FakeGitHub{
		ClientID: "client-id", ClientSecret: "client-secret", user: user,
		codes: map[string]string{}, tokens: map[string]bool{},
		installations: map[int64]FakeInstallation{}, instTokens: map[string]int64{}, scopes: map[string]FakeTokenScope{},
		checkRuns: map[int64]*FakeCheckRun{}, comments: map[int64]*FakeComment{},
	}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /login/oauth/access_token", g.token)
	mux.HandleFunc("GET /user", g.userAPI(func() any {
		return map[string]any{"id": g.user.ID, "login": g.user.Login, "name": g.user.Name, "avatar_url": g.user.AvatarURL}
	}))
	mux.HandleFunc("GET /user/emails", g.userAPI(func() any { return g.user.Emails }))
	mux.HandleFunc("GET /user/installations", g.userAPI(g.userInstallations))
	mux.HandleFunc("GET /app/installations/{id}", g.appAPI(g.installation))
	mux.HandleFunc("POST /app/installations/{id}/access_tokens", g.appAPI(g.installationToken))
	mux.HandleFunc("GET /installation/repositories", g.installationAPI(g.installationRepos))
	mux.HandleFunc("GET /repos/{owner}/{repo}/branches/{branch}", g.repoAPI(g.branch))
	mux.HandleFunc("GET /repos/{owner}/{repo}/git/trees/{sha}", g.repoAPI(g.tree))
	mux.HandleFunc("GET /repos/{owner}/{repo}/git/blobs/{sha}", g.repoAPI(g.blob))
	mux.HandleFunc("POST /repos/{owner}/{repo}/check-runs", g.repoAPI(g.createCheckRun))
	mux.HandleFunc("PATCH /repos/{owner}/{repo}/check-runs/{id}", g.repoAPI(g.updateCheckRun))
	mux.HandleFunc("POST /repos/{owner}/{repo}/issues/{number}/comments", g.repoAPI(g.createComment))
	mux.HandleFunc("PATCH /repos/{owner}/{repo}/issues/comments/{id}", g.repoAPI(g.updateComment))
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	g.URL = srv.URL
	return g
}

// EnableApp makes the fake a GitHub App as well, with a fresh private key.
func (g *FakeGitHub) EnableApp(t testing.TB) {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	g.mu.Lock()
	g.appKey = key
	g.mu.Unlock()
}

// Config returns the configuration that points August at this fake; it
// includes the App after EnableApp.
func (g *FakeGitHub) Config(t testing.TB) *config.GitHub {
	t.Helper()
	u, err := url.Parse(g.URL)
	if err != nil {
		t.Fatal(err)
	}
	c := &config.GitHub{ClientID: g.ClientID, ClientSecret: g.ClientSecret, WebURL: u, APIURL: u}
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.appKey != nil {
		c.App = &config.GitHubApp{ID: FakeAppID, Slug: FakeAppSlug, PrivateKey: g.appKey, WebhookSecret: []byte(FakeWebhookSecret)}
	}
	return c
}

// SetInstallation adds or replaces an installation of the App.
func (g *FakeGitHub) SetInstallation(inst FakeInstallation) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.installations[inst.ID] = inst
}

// RemoveInstallation plays an uninstall whose webhook never arrives.
func (g *FakeGitHub) RemoveInstallation(id int64) {
	g.mu.Lock()
	defer g.mu.Unlock()
	delete(g.installations, id)
}

// Authorize plays the user approving the consent page opened at authURL and
// returns the callback query GitHub would redirect the browser with.
func (g *FakeGitHub) Authorize(t testing.TB, authURL string) url.Values {
	t.Helper()
	u, err := url.Parse(authURL)
	if err != nil {
		t.Fatal(err)
	}
	q := u.Query()
	if q.Get("client_id") != g.ClientID || q.Get("code_challenge_method") != "S256" || q.Get("code_challenge") == "" {
		t.Fatalf("bad authorize request: %s", authURL)
	}
	code := "code-" + q.Get("state")
	g.mu.Lock()
	g.codes[code] = q.Get("code_challenge")
	g.mu.Unlock()
	return url.Values{"code": {code}, "state": {q.Get("state")}}
}

// SignWebhook returns the X-Hub-Signature-256 value GitHub sends for body.
func SignWebhook(body []byte) string {
	mac := hmac.New(sha256.New, []byte(FakeWebhookSecret))
	mac.Write(body)
	return "sha256=" + hex.EncodeToString(mac.Sum(nil))
}

// token exchanges a code for an access token after checking the PKCE verifier.
func (g *FakeGitHub) token(w http.ResponseWriter, r *http.Request) {
	if r.ParseForm() != nil || r.Form.Get("client_id") != g.ClientID || r.Form.Get("client_secret") != g.ClientSecret {
		http.Error(w, "bad client", http.StatusUnauthorized)
		return
	}
	g.mu.Lock()
	challenge, ok := g.codes[r.Form.Get("code")]
	delete(g.codes, r.Form.Get("code"))
	sum := sha256.Sum256([]byte(r.Form.Get("code_verifier")))
	if !ok || base64.RawURLEncoding.EncodeToString(sum[:]) != challenge {
		g.mu.Unlock()
		http.Error(w, "bad code or verifier", http.StatusBadRequest)
		return
	}
	g.tokens[fakeUserToken] = true
	g.mu.Unlock()
	writeJSON(w, map[string]string{"access_token": fakeUserToken, "token_type": "bearer"})
}

// userAPI wraps an endpoint that needs an issued user access token.
func (g *FakeGitHub) userAPI(body func() any) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		g.mu.Lock()
		ok := g.tokens[bearer(r)]
		g.mu.Unlock()
		if !ok {
			http.Error(w, "bad token", http.StatusUnauthorized)
			return
		}
		g.mu.Lock()
		defer g.mu.Unlock()
		writeJSON(w, body())
	}
}

// userInstallations lists the installations the signed-in user can access.
func (g *FakeGitHub) userInstallations() any {
	var out []map[string]int64
	for _, inst := range g.installations {
		if slices.Contains(inst.Users, g.user.ID) {
			out = append(out, map[string]int64{"id": inst.ID})
		}
	}
	return map[string]any{"total_count": len(out), "installations": out}
}

// appAPI wraps an endpoint that needs a valid App JWT; fn gets the
// installation named in the path, or answers 404 itself.
func (g *FakeGitHub) appAPI(fn func(w http.ResponseWriter, r *http.Request, inst FakeInstallation)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		g.mu.Lock()
		defer g.mu.Unlock()
		if err := g.verifyJWT(bearer(r)); err != nil {
			http.Error(w, err.Error(), http.StatusUnauthorized)
			return
		}
		id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
		inst, ok := g.installations[id]
		if !ok {
			http.NotFound(w, r)
			return
		}
		fn(w, r, inst)
	}
}

func (g *FakeGitHub) installation(w http.ResponseWriter, _ *http.Request, inst FakeInstallation) {
	writeJSON(w, map[string]any{"id": inst.ID, "account": map[string]string{"login": inst.Account}})
}

// FakeTokenScope is what an installation token was asked to be narrowed to.
type FakeTokenScope struct {
	RepositoryIDs []int64           `json:"repository_ids"`
	Permissions   map[string]string `json:"permissions"`
}

// TokenScope returns the scope requested for an installation token.
func (g *FakeGitHub) TokenScope(token string) FakeTokenScope {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.scopes[token]
}

func (g *FakeGitHub) installationToken(w http.ResponseWriter, r *http.Request, inst FakeInstallation) {
	var scope FakeTokenScope
	_ = json.NewDecoder(r.Body).Decode(&scope)
	tok := "ghs_" + rand.Text()
	g.instTokens[tok] = inst.ID
	g.scopes[tok] = scope
	w.WriteHeader(http.StatusCreated)
	writeJSON(w, map[string]any{"token": tok, "expires_at": time.Now().Add(time.Hour).UTC().Format(time.RFC3339)})
}

// installationAPI wraps an endpoint that needs an installation token; fn
// gets the token's installation.
func (g *FakeGitHub) installationAPI(fn func(w http.ResponseWriter, r *http.Request, inst FakeInstallation)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		g.mu.Lock()
		defer g.mu.Unlock()
		id, ok := g.instTokens[bearer(r)]
		if !ok {
			http.Error(w, "bad installation token", http.StatusUnauthorized)
			return
		}
		fn(w, r, g.installations[id])
	}
}

// installationRepos pages through the installation's repositories.
func (g *FakeGitHub) installationRepos(w http.ResponseWriter, r *http.Request, inst FakeInstallation) {
	repos := inst.Repos
	per, _ := strconv.Atoi(r.URL.Query().Get("per_page"))
	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	per, page = max(per, 30), max(page, 1)
	start := min((page-1)*per, len(repos))
	end := min(start+per, len(repos))
	writeJSON(w, map[string]any{"total_count": len(repos), "repositories": repos[start:end]})
}

// repoAPI wraps an endpoint on /repos/{owner}/{repo}/… that the token's
// installation must be able to see; otherwise GitHub answers 404.
func (g *FakeGitHub) repoAPI(fn func(w http.ResponseWriter, r *http.Request, repo FakeRepo)) http.HandlerFunc {
	return g.installationAPI(func(w http.ResponseWriter, r *http.Request, inst FakeInstallation) {
		for _, repo := range inst.Repos {
			if repo.FullName == r.PathValue("owner")+"/"+r.PathValue("repo") {
				fn(w, r, repo)
				return
			}
		}
		http.NotFound(w, r)
	})
}

// branch returns a branch head.
func (g *FakeGitHub) branch(w http.ResponseWriter, r *http.Request, repo FakeRepo) {
	sha, ok := repo.Branches[r.PathValue("branch")]
	if !ok {
		http.NotFound(w, r)
		return
	}
	writeJSON(w, map[string]any{"name": r.PathValue("branch"), "commit": map[string]string{"sha": sha}})
}

// verifyJWT checks an RS256 App JWT like GitHub does: signature, issuer, expiry.
func (g *FakeGitHub) verifyJWT(tok string) error {
	if g.appKey == nil {
		return fmt.Errorf("app not enabled")
	}
	parts := strings.Split(tok, ".")
	if len(parts) != 3 {
		return fmt.Errorf("not a JWT")
	}
	sig, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil {
		return err
	}
	sum := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
	if err := rsa.VerifyPKCS1v15(&g.appKey.PublicKey, crypto.SHA256, sum[:], sig); err != nil {
		return fmt.Errorf("bad signature: %w", err)
	}
	raw, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return err
	}
	var c struct {
		Iss string `json:"iss"`
		Iat int64  `json:"iat"`
		Exp int64  `json:"exp"`
	}
	if err := json.Unmarshal(raw, &c); err != nil {
		return err
	}
	now := time.Now().Unix()
	if c.Iss != strconv.Itoa(FakeAppID) || c.Iat > now || c.Exp <= now || c.Exp-c.Iat > 600 {
		return fmt.Errorf("bad claims %+v", c)
	}
	return nil
}

func bearer(r *http.Request) string {
	return strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
}

func writeJSON(w http.ResponseWriter, v any) {
	if w.Header().Get("Content-Type") == "" {
		w.Header().Set("Content-Type", "application/json")
	}
	_ = json.NewEncoder(w).Encode(v)
}
