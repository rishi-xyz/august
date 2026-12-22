package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"

	"github.com/august-dev/august/backend/internal/auth"
	"github.com/august-dev/august/backend/internal/config"
	"github.com/august-dev/august/backend/internal/secrets"
	"github.com/august-dev/august/backend/internal/store"
	"github.com/august-dev/august/backend/internal/testutil"
)

const (
	origin = "https://app.example.com"
	email  = "dev@example.com"
)

type testAPI struct {
	h      http.Handler
	mail   *testutil.Mailbox
	mailer *auth.MagicLinkWorker // sends queued sign-in email to mail
	db     *store.Store
	gh     *testutil.FakeGitHub // set by newGitHubAPI
}

// newTestAPI serves the API on a fresh database; gh may be nil (GitHub off).
// Artifact storage is a placeholder unless an option sets Options.S3.
func newTestAPI(t *testing.T, gh *testutil.FakeGitHub, opts ...func(*Options)) testAPI {
	t.Helper()
	pub, _ := url.Parse(origin)
	db := testutil.NewStore(t)
	log, _ := testutil.NewLogger()
	mb := &testutil.Mailbox{}
	o := Options{Store: db, Log: log, PublicURL: pub, S3: config.S3{Region: "us-east-1", Bucket: "unused"}, SecretsKey: make([]byte, secrets.KeyBytes)}
	if gh != nil {
		o.GitHub = gh.Config(t)
	}
	for _, opt := range opts {
		opt(&o)
	}
	h, err := New(o)
	if err != nil {
		t.Fatal(err)
	}
	mailer := &auth.MagicLinkWorker{Service: auth.New(auth.Options{Store: db, Mailer: mb, Log: log, PublicURL: pub})}
	return testAPI{h: h, mail: mb, mailer: mailer, db: db}
}

// req describes one request; zero fields are left out.
type req struct {
	method, path, body string
	session, csrf      string
	remote             string // the peer address, "ip:port"; httptest's default when empty
	cookies            []*http.Cookie
	header             map[string]string
}

func (a testAPI) do(t *testing.T, r req) *httptest.ResponseRecorder {
	t.Helper()
	hr := httptest.NewRequest(r.method, r.path, strings.NewReader(r.body))
	if r.remote != "" {
		hr.RemoteAddr = r.remote
	}
	if r.body != "" {
		hr.Header.Set("Content-Type", "application/json")
	}
	if r.method != http.MethodGet {
		hr.Header.Set("Origin", origin) // what a browser on the dashboard sends
	}
	if r.session != "" {
		hr.AddCookie(&http.Cookie{Name: auth.SessionCookie, Value: r.session})
	}
	for _, c := range r.cookies {
		hr.AddCookie(c)
	}
	if r.csrf != "" {
		hr.Header.Set(auth.CSRFHeader, r.csrf)
	}
	for k, v := range r.header {
		hr.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	a.h.ServeHTTP(rec, hr)
	return rec
}

// cookie returns the Set-Cookie named name from rec.
func cookie(t *testing.T, rec *httptest.ResponseRecorder, name string) *http.Cookie {
	t.Helper()
	for _, c := range rec.Result().Cookies() {
		if c.Name == name {
			return c
		}
	}
	t.Fatalf("no %s cookie in %v", name, rec.Header().Values("Set-Cookie"))
	return nil
}

// signIn runs the magic-link flow and returns the session token and CSRF token.
func (a testAPI) signIn(t *testing.T, addr string) (string, string) {
	t.Helper()
	if rec := a.do(t, req{method: "POST", path: "/v1/auth/magic-link", body: `{"email":"` + addr + `"}`}); rec.Code != http.StatusAccepted {
		t.Fatalf("magic-link: %d %s", rec.Code, rec.Body)
	}
	testutil.WorkJobs(t, a.db, a.mailer)
	rec := a.do(t, req{method: "POST", path: "/v1/auth/magic-link/verify", body: `{"token":"` + a.mail.MagicLinkToken(t, addr) + `"}`})
	if rec.Code != http.StatusNoContent || rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("verify: %d %v %s", rec.Code, rec.Header(), rec.Body)
	}
	session := cookie(t, rec, auth.SessionCookie).Value
	return session, a.me(t, session).CsrfToken
}

func (a testAPI) me(t *testing.T, session string) Me {
	t.Helper()
	rec := a.do(t, req{method: "GET", path: "/v1/me", session: session})
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /v1/me: %d %s", rec.Code, rec.Body)
	}
	var me Me
	if err := json.Unmarshal(rec.Body.Bytes(), &me); err != nil {
		t.Fatal(err)
	}
	return me
}

// wantProblem fails unless rec is a problem response with status.
func wantProblem(t *testing.T, rec *httptest.ResponseRecorder, status int) {
	t.Helper()
	if rec.Code != status || rec.Header().Get("Content-Type") != "application/problem+json" {
		t.Fatalf("got %d %q %s, want a %d problem", rec.Code, rec.Header().Get("Content-Type"), rec.Body, status)
	}
}

func TestSignInAndOut(t *testing.T) {
	t.Parallel()
	a := newTestAPI(t, nil)
	session, csrf := a.signIn(t, email)

	me := a.me(t, session)
	if string(me.User.Email) != email || len(me.Orgs) != 0 || csrf == "" {
		t.Errorf("me = %+v", me)
	}

	wantProblem(t, a.do(t, req{method: "POST", path: "/v1/auth/logout", session: session}), http.StatusForbidden)
	wantProblem(t, a.do(t, req{method: "POST", path: "/v1/auth/logout", session: session, csrf: "wrong"}), http.StatusForbidden)

	rec := a.do(t, req{method: "POST", path: "/v1/auth/logout", session: session, csrf: csrf})
	if rec.Code != http.StatusNoContent || cookie(t, rec, auth.SessionCookie).MaxAge >= 0 {
		t.Fatalf("logout: %d %v", rec.Code, rec.Header())
	}
	wantProblem(t, a.do(t, req{method: "GET", path: "/v1/me", session: session}), http.StatusUnauthorized)
}

func TestSessionRequired(t *testing.T) {
	t.Parallel()
	a := newTestAPI(t, nil)
	for _, r := range []req{
		{method: "GET", path: "/v1/me"},
		{method: "GET", path: "/v1/me", session: "not-a-session"},
		{method: "GET", path: "/v1/me/sessions"},
		{method: "POST", path: "/v1/auth/logout"},
		{method: "DELETE", path: "/v1/me/sessions/0190a6a0-0000-7000-8000-000000000000"},
	} {
		wantProblem(t, a.do(t, r), http.StatusUnauthorized)
	}
}

func TestCrossOriginRefused(t *testing.T) {
	t.Parallel()
	a := newTestAPI(t, nil)
	body := `{"email":"` + email + `"}`
	for name, h := range map[string]map[string]string{
		"other origin":     {"Origin": "https://evil.example"},
		"cross-site fetch": {"Sec-Fetch-Site": "cross-site"},
		"http downgrade":   {"Origin": "http://app.example.com"},
	} {
		t.Run(name, func(t *testing.T) {
			wantProblem(t, a.do(t, req{method: "POST", path: "/v1/auth/magic-link", body: body, header: h}), http.StatusForbidden)
		})
	}
	if len(a.mail.Messages()) != 0 {
		t.Error("a refused request still sent mail")
	}
	// Non-browser clients send no Origin and are not refused for it.
	noOrigin := httptest.NewRequest("POST", "/v1/auth/magic-link", strings.NewReader(body))
	noOrigin.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	a.h.ServeHTTP(rec, noOrigin)
	if rec.Code != http.StatusAccepted {
		t.Errorf("no Origin: %d %s", rec.Code, rec.Body)
	}
}

func TestAuthBadRequests(t *testing.T) {
	t.Parallel()
	a := newTestAPI(t, nil)
	tests := []struct {
		name string
		r    req
		want int
	}{
		{"invalid email", req{method: "POST", path: "/v1/auth/magic-link", body: `{"email":"nope"}`}, http.StatusBadRequest},
		{"malformed json", req{method: "POST", path: "/v1/auth/magic-link", body: `{`}, http.StatusBadRequest},
		{"oversized body", req{method: "POST", path: "/v1/auth/magic-link", body: `{"email":"` + strings.Repeat("a", maxBodyBytes) + `"}`}, http.StatusBadRequest},
		{"unknown token", req{method: "POST", path: "/v1/auth/magic-link/verify", body: `{"token":"x"}`}, http.StatusUnauthorized},
		{"github off", req{method: "GET", path: "/v1/auth/github/start"}, http.StatusNotFound},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			wantProblem(t, a.do(t, tt.r), tt.want)
		})
	}
	for range 5 {
		a.do(t, req{method: "POST", path: "/v1/auth/magic-link", body: `{"email":"` + email + `"}`})
	}
	rec := a.do(t, req{method: "POST", path: "/v1/auth/magic-link", body: `{"email":"` + email + `"}`})
	wantProblem(t, rec, http.StatusTooManyRequests)
	if s, err := strconv.Atoi(rec.Header().Get("Retry-After")); err != nil || s < 1 || s > 15*60 {
		t.Errorf("Retry-After = %q", rec.Header().Get("Retry-After"))
	}
}

// TestAuthIPLimit: every /v1/auth/ operation counts against the client's
// address; other addresses and other operations are unaffected.
func TestAuthIPLimit(t *testing.T) {
	t.Parallel()
	a := newTestAPI(t, nil)
	const host = "198.51.100.20:5000"
	for i := range authIPMax {
		body := fmt.Sprintf(`{"email":"user%d@example.com"}`, i)
		if rec := a.do(t, req{method: "POST", path: "/v1/auth/magic-link", body: body, remote: host}); rec.Code != http.StatusAccepted {
			t.Fatalf("request %d: %d %s", i+1, rec.Code, rec.Body)
		}
	}
	rec := a.do(t, req{method: "POST", path: "/v1/auth/magic-link/verify", body: `{"token":"x"}`, remote: host})
	wantProblem(t, rec, http.StatusTooManyRequests)
	if rec.Header().Get("Retry-After") == "" {
		t.Error("no Retry-After")
	}
	if got := a.do(t, req{method: "POST", path: "/v1/auth/magic-link/verify", body: `{"token":"x"}`, remote: "198.51.100.21:5000"}).Code; got != http.StatusUnauthorized {
		t.Errorf("another address: %d, want 401 (not limited)", got)
	}
	if got := a.do(t, req{method: "GET", path: "/healthz", remote: host}).Code; got != http.StatusOK {
		t.Errorf("an operation outside /v1/auth/: %d", got)
	}
}

func TestMySessions(t *testing.T) {
	t.Parallel()
	a := newTestAPI(t, nil)
	laptop, csrf := a.signIn(t, email)
	phone, _ := a.signIn(t, email)

	list := func() []Session {
		rec := a.do(t, req{method: "GET", path: "/v1/me/sessions", session: laptop})
		var out []Session
		if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &out) != nil {
			t.Fatalf("list sessions: %d %s", rec.Code, rec.Body)
		}
		return out
	}
	sessions := list()
	if len(sessions) != 2 || sessions[0].Current == sessions[1].Current {
		t.Fatalf("sessions = %+v, want two with one current", sessions)
	}
	other := sessions[0]
	if other.Current {
		other = sessions[1]
	}
	rec := a.do(t, req{method: "DELETE", path: "/v1/me/sessions/" + other.Id.String(), session: laptop, csrf: csrf})
	if rec.Code != http.StatusNoContent {
		t.Fatalf("revoke: %d %s", rec.Code, rec.Body)
	}
	if s := list(); len(s) != 1 || !s[0].Current {
		t.Errorf("after revoke: %+v", s)
	}
	wantProblem(t, a.do(t, req{method: "GET", path: "/v1/me", session: phone}), http.StatusUnauthorized)
}

func TestGitHubSignInRedirects(t *testing.T) {
	t.Parallel()
	gh := testutil.NewFakeGitHub(t, testutil.GitHubUser{ID: 9, Login: "octo", Emails: []testutil.GitHubEmail{{Email: email, Primary: true, Verified: true}}})
	a := newTestAPI(t, gh)

	start := a.do(t, req{method: "GET", path: "/v1/auth/github/start?return_to=%2Facme%2Fruns"})
	if start.Code != http.StatusFound || !strings.HasPrefix(start.Header().Get("Location"), gh.URL+"/login/oauth/authorize?") {
		t.Fatalf("start: %d %v", start.Code, start.Header())
	}
	location, _ := url.Parse(start.Header().Get("Location"))
	if got := location.Query().Get("redirect_uri"); got != origin+"/api/v1/auth/github/callback" {
		t.Errorf("redirect_uri = %q", got)
	}
	state := cookie(t, start, auth.OAuthCookie)
	cb := gh.Authorize(t, start.Header().Get("Location"))

	fail := a.do(t, req{method: "GET", path: "/v1/auth/github/callback?code=" + cb.Get("code") + "&state=forged", cookies: []*http.Cookie{state}})
	if fail.Code != http.StatusFound || fail.Header().Get("Location") != origin+"/login?error=github" {
		t.Errorf("forged state: %d %v", fail.Code, fail.Header())
	}

	ok := a.do(t, req{method: "GET", path: "/v1/auth/github/callback?" + cb.Encode(), cookies: []*http.Cookie{state}})
	if ok.Code != http.StatusFound || ok.Header().Get("Location") != origin+"/acme/runs" {
		t.Fatalf("callback: %d %v", ok.Code, ok.Header())
	}
	if cookie(t, ok, auth.OAuthCookie).MaxAge >= 0 {
		t.Error("OAuth state cookie not cleared")
	}
	if me := a.me(t, cookie(t, ok, auth.SessionCookie).Value); me.User.Name != "octo" {
		t.Errorf("me = %+v", me)
	}
}
