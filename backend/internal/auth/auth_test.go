package auth_test

import (
	"errors"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/august-dev/august/backend/internal/auth"
	"github.com/august-dev/august/backend/internal/jobs"
	"github.com/august-dev/august/backend/internal/ratelimit"
	"github.com/august-dev/august/backend/internal/store"
	"github.com/august-dev/august/backend/internal/testutil"
)

const email = "dev@example.com"

var client = auth.Client{IP: "203.0.113.7", UserAgent: "test-agent"}

type env struct {
	svc   *auth.Service
	store *store.Store
	dbURL string
	mail  *testutil.Mailbox
}

// newEnv builds a Service on a fresh database; gh may be nil (GitHub off).
func newEnv(t *testing.T, gh *testutil.FakeGitHub) env {
	t.Helper()
	e := env{dbURL: testutil.NewDatabase(t), mail: &testutil.Mailbox{}}
	e.store = testutil.OpenStore(t, e.dbURL)
	log, _ := testutil.NewLogger()
	q, err := jobs.NewInserter(e.store, log)
	if err != nil {
		t.Fatal(err)
	}
	o := auth.Options{Store: e.store, Jobs: q, Mailer: e.mail, Log: log, PublicURL: mustURL(t, "https://app.example.com")}
	if gh != nil {
		o.GitHub = gh.Config(t)
	}
	e.svc = auth.New(o)
	return e
}

// request asks for a magic link and, when that succeeds, works the queued
// email job as the worker process would.
func (e env) request(t *testing.T, addr string) error {
	t.Helper()
	err := e.svc.RequestMagicLink(t.Context(), addr)
	if err == nil {
		if n := testutil.WorkJobs(t, e.store, &auth.MagicLinkWorker{Service: e.svc}); n != 1 {
			t.Fatalf("%d sign-in email jobs, want 1", n)
		}
	}
	return err
}

func mustURL(t *testing.T, s string) *url.URL {
	t.Helper()
	u, err := url.Parse(s)
	if err != nil {
		t.Fatal(err)
	}
	return u
}

// signIn runs the magic-link flow and returns the session cookie.
func (e env) signIn(t *testing.T, addr string) *http.Cookie {
	t.Helper()
	if err := e.request(t, addr); err != nil {
		t.Fatal(err)
	}
	c, err := e.svc.VerifyMagicLink(t.Context(), e.mail.MagicLinkToken(t, addr), client)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestMagicLinkSignIn(t *testing.T) {
	t.Parallel()
	e := newEnv(t, nil)
	if err := e.request(t, " "+email+" "); err != nil {
		t.Fatal(err)
	}
	msgs := e.mail.Messages()
	if len(msgs) != 1 || msgs[0].To != email || !strings.Contains(msgs[0].Text, "https://app.example.com/auth/verify#token=") {
		t.Fatalf("sent %+v", msgs)
	}
	token := e.mail.MagicLinkToken(t, email)

	c, err := e.svc.VerifyMagicLink(t.Context(), token, client)
	if err != nil {
		t.Fatal(err)
	}
	checkSessionCookie(t, c)
	id, err := e.svc.Authenticate(t.Context(), c.Value)
	if err != nil || id.User.Email != email || id.Session.Ip != client.IP || id.Session.UserAgent != client.UserAgent {
		t.Fatalf("Authenticate = %+v, %v", id, err)
	}

	if _, err := e.svc.VerifyMagicLink(t.Context(), token, client); !errors.Is(err, auth.ErrUnauthenticated) {
		t.Errorf("second use of the token: err = %v, want ErrUnauthenticated", err)
	}
	// Signing in again reuses the same user.
	again, err := e.svc.Authenticate(t.Context(), e.signIn(t, "DEV@example.com").Value)
	if err != nil || again.User.ID != id.User.ID {
		t.Errorf("second sign-in user = %v (%v), want %v", again.User.ID, err, id.User.ID)
	}
}

// checkSessionCookie fails unless c is a hardened, 30-day session cookie.
func checkSessionCookie(t *testing.T, c *http.Cookie) {
	t.Helper()
	hardened := c.HttpOnly && c.Secure && c.SameSite == http.SameSiteLaxMode && c.Path == "/" && c.Domain == ""
	if c.Name != auth.SessionCookie || !hardened || c.MaxAge != int(auth.SessionTTL.Seconds()) {
		t.Errorf("session cookie = %+v", c)
	}
}

func TestMagicLinkRejects(t *testing.T) {
	t.Parallel()
	e := newEnv(t, nil)
	for _, bad := range []string{"", "not-an-email", "Dev <dev@example.com>", "a@b.c\r\nBcc: x@y.z", strings.Repeat("a", 250) + "@b.cd"} {
		if err := e.request(t, bad); !errors.Is(err, auth.ErrInvalidEmail) {
			t.Errorf("RequestMagicLink(%q) = %v, want ErrInvalidEmail", bad, err)
		}
	}
	for _, bad := range []string{"", "unknown-token"} {
		if _, err := e.svc.VerifyMagicLink(t.Context(), bad, client); !errors.Is(err, auth.ErrUnauthenticated) {
			t.Errorf("VerifyMagicLink(%q) = %v, want ErrUnauthenticated", bad, err)
		}
	}
	if len(e.mail.Messages()) != 0 {
		t.Error("an email was sent for an invalid request")
	}
}

func TestMagicLinkExpires(t *testing.T) {
	t.Parallel()
	e := newEnv(t, nil)
	if err := e.request(t, email); err != nil {
		t.Fatal(err)
	}
	testutil.ExecSQL(t, e.dbURL, "UPDATE login_tokens SET expires_at = now() - interval '1 second'")
	if _, err := e.svc.VerifyMagicLink(t.Context(), e.mail.MagicLinkToken(t, email), client); !errors.Is(err, auth.ErrUnauthenticated) {
		t.Errorf("expired token: err = %v, want ErrUnauthenticated", err)
	}
}

func TestMagicLinkRateLimit(t *testing.T) {
	t.Parallel()
	e := newEnv(t, nil)
	for i := range 5 {
		if err := e.request(t, email); err != nil {
			t.Fatalf("request %d: %v", i+1, err)
		}
	}
	for _, addr := range []string{email, strings.ToUpper(email)} { // addresses are case-insensitive
		if err := e.request(t, addr); !errors.Is(err, auth.ErrRateLimited) || ratelimit.RetryAfter(err) <= 0 {
			t.Fatalf("request for %s after 5 = %v, want ErrRateLimited with a retry time", addr, err)
		}
	}
	if err := e.request(t, "other@example.com"); err != nil {
		t.Errorf("another address is limited separately: %v", err)
	}
}

func TestSessions(t *testing.T) {
	t.Parallel()
	e := newEnv(t, nil)
	c := e.signIn(t, email)
	id, err := e.svc.Authenticate(t.Context(), c.Value)
	if err != nil {
		t.Fatal(err)
	}

	// Sliding expiry: a session idle for over an hour is renewed on use.
	testutil.ExecSQL(t, e.dbURL, "UPDATE sessions SET last_seen_at = now() - interval '2 hours', expires_at = now() + interval '1 day'")
	if _, err := e.svc.Authenticate(t.Context(), c.Value); err != nil {
		t.Fatal(err)
	}
	renewed, err := e.svc.Authenticate(t.Context(), c.Value)
	if err != nil || renewed.Session.ExpiresAt.Sub(renewed.Session.LastSeenAt) < auth.SessionTTL-1e9 {
		t.Errorf("session not renewed: %+v, %v", renewed.Session, err)
	}

	if !auth.ValidCSRF(id, id.CSRFToken()) || auth.ValidCSRF(id, "") || auth.ValidCSRF(id, auth.CSRFToken("other")) {
		t.Error("CSRF check accepts the wrong token or rejects the right one")
	}

	if err := e.svc.Logout(t.Context(), id); err != nil {
		t.Fatal(err)
	}
	for _, tok := range []string{c.Value, "", "garbage"} {
		if _, err := e.svc.Authenticate(t.Context(), tok); !errors.Is(err, auth.ErrUnauthenticated) {
			t.Errorf("Authenticate(%q) after logout = %v, want ErrUnauthenticated", tok, err)
		}
	}
}

func TestSessionExpires(t *testing.T) {
	t.Parallel()
	e := newEnv(t, nil)
	c := e.signIn(t, email)
	testutil.ExecSQL(t, e.dbURL, "UPDATE sessions SET expires_at = now() - interval '1 second'")
	if _, err := e.svc.Authenticate(t.Context(), c.Value); !errors.Is(err, auth.ErrUnauthenticated) {
		t.Errorf("expired session: err = %v, want ErrUnauthenticated", err)
	}
}

// githubFlow runs start → consent → callback and returns FinishGitHub's results.
func githubFlow(t *testing.T, e env, gh *testutil.FakeGitHub, returnTo string) (*http.Cookie, string, error) {
	t.Helper()
	authURL, state, err := e.svc.StartGitHub(returnTo)
	if err != nil {
		t.Fatal(err)
	}
	if state.Name != auth.OAuthCookie || !state.HttpOnly || !state.Secure {
		t.Errorf("state cookie = %+v", state)
	}
	cb := gh.Authorize(t, authURL)
	return e.svc.FinishGitHub(t.Context(), cb.Get("code"), cb.Get("state"), state.Value, client)
}

func TestGitHubSignIn(t *testing.T) {
	t.Parallel()
	gh := testutil.NewFakeGitHub(t, testutil.GitHubUser{
		ID: 42, Login: "octo", AvatarURL: "https://avatars.example/42",
		Emails: []testutil.GitHubEmail{{Email: "old@example.com", Verified: true}, {Email: email, Primary: true, Verified: true}},
	})
	e := newEnv(t, gh)
	// A user who signed in by email before is linked, not duplicated.
	existing, err := e.svc.Authenticate(t.Context(), e.signIn(t, email).Value)
	if err != nil {
		t.Fatal(err)
	}

	c, returnTo, err := githubFlow(t, e, gh, "/acme/runs?page=2")
	if err != nil {
		t.Fatal(err)
	}
	if returnTo != "/acme/runs?page=2" {
		t.Errorf("returnTo = %q", returnTo)
	}
	id, err := e.svc.Authenticate(t.Context(), c.Value)
	if err != nil {
		t.Fatal(err)
	}
	u := id.User
	if u.ID != existing.User.ID || u.GithubUserID == nil || *u.GithubUserID != 42 || u.Name != "octo" || u.AvatarUrl == nil {
		t.Errorf("user = %+v, want the existing user linked to GitHub 42, named after the login", u)
	}
	if got := e.svc.DashboardURL(returnTo); got != "https://app.example.com/acme/runs?page=2" {
		t.Errorf("DashboardURL = %q", got)
	}
}

func TestGitHubSignInFailures(t *testing.T) {
	t.Parallel()
	unverified := testutil.GitHubUser{ID: 7, Login: "u", Emails: []testutil.GitHubEmail{{Email: email, Primary: true}}}
	gh := testutil.NewFakeGitHub(t, unverified)
	e := newEnv(t, gh)

	if _, _, err := githubFlow(t, e, gh, "/"); !errors.Is(err, auth.ErrGitHubLogin) {
		t.Errorf("unverified email: err = %v, want ErrGitHubLogin", err)
	}
	if _, err := e.store.GetUserByEmail(t.Context(), email); !errors.Is(err, pgx.ErrNoRows) {
		t.Errorf("a user was created from an unverified email: %v", err)
	}

	authURL, state, err := e.svc.StartGitHub("/")
	if err != nil {
		t.Fatal(err)
	}
	cb := gh.Authorize(t, authURL)
	tests := map[string][3]string{ // code, state, cookie
		"state mismatch":  {cb.Get("code"), "forged", state.Value},
		"no cookie":       {cb.Get("code"), cb.Get("state"), ""},
		"garbage cookie":  {cb.Get("code"), cb.Get("state"), "%%%"},
		"no code":         {"", cb.Get("state"), state.Value},
		"code not issued": {"stolen", cb.Get("state"), state.Value},
	}
	for name, in := range tests {
		if _, _, err := e.svc.FinishGitHub(t.Context(), in[0], in[1], in[2], client); !errors.Is(err, auth.ErrGitHubLogin) {
			t.Errorf("%s: err = %v, want ErrGitHubLogin", name, err)
		}
	}
}

func TestGitHubDisabled(t *testing.T) {
	t.Parallel()
	e := newEnv(t, nil)
	if e.svc.GitHubEnabled() {
		t.Fatal("GitHubEnabled() = true without config")
	}
	if _, _, err := e.svc.StartGitHub("/"); !errors.Is(err, auth.ErrGitHubDisabled) {
		t.Errorf("StartGitHub = %v, want ErrGitHubDisabled", err)
	}
}

func TestReturnToIsSanitized(t *testing.T) {
	t.Parallel()
	gh := testutil.NewFakeGitHub(t, testutil.GitHubUser{ID: 1, Login: "a", Emails: []testutil.GitHubEmail{{Email: email, Primary: true, Verified: true}}})
	e := newEnv(t, gh)
	for in, want := range map[string]string{
		"":                     "/",
		"/ok":                  "/ok",
		"https://evil.example": "/",
		"//evil.example":       "/",
		"/\\evil.example":      "/",
		"/a\r\nSet-Cookie: x":  "/",
		"relative":             "/",
	} {
		_, got, err := githubFlow(t, e, gh, in)
		if err != nil || got != want {
			t.Errorf("returnTo %q → %q (%v), want %q", in, got, err, want)
		}
	}
}
