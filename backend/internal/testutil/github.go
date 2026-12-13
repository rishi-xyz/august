package testutil

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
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

// FakeGitHub serves the OAuth and API endpoints that sign-in uses. It checks
// the client credentials and the PKCE verifier like the real service.
type FakeGitHub struct {
	URL          string // web and API base URL
	ClientID     string
	ClientSecret string

	mu     sync.Mutex
	user   GitHubUser
	codes  map[string]string // code → PKCE challenge
	tokens map[string]bool   // issued access tokens
}

// NewFakeGitHub starts a fake GitHub that signs in user; it stops with the test.
func NewFakeGitHub(t testing.TB, user GitHubUser) *FakeGitHub {
	t.Helper()
	g := &FakeGitHub{ClientID: "client-id", ClientSecret: "client-secret", user: user, codes: map[string]string{}, tokens: map[string]bool{}}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /login/oauth/access_token", g.token)
	mux.HandleFunc("GET /user", g.api(func() any {
		return map[string]any{"id": g.user.ID, "login": g.user.Login, "name": g.user.Name, "avatar_url": g.user.AvatarURL}
	}))
	mux.HandleFunc("GET /user/emails", g.api(func() any { return g.user.Emails }))
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	g.URL = srv.URL
	return g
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
	g.tokens["gho_test"] = true
	g.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]string{"access_token": "gho_test", "token_type": "bearer"})
}

// api wraps a JSON API endpoint that needs an issued access token.
func (g *FakeGitHub) api(body func() any) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		g.mu.Lock()
		ok := g.tokens[strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")]
		g.mu.Unlock()
		if !ok {
			http.Error(w, "bad token", http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(body())
	}
}
