package api

import (
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/august-dev/august/backend/internal/github"
	"github.com/august-dev/august/backend/internal/githubapp"
	"github.com/august-dev/august/backend/internal/store"
	"github.com/august-dev/august/backend/internal/testutil"
)

// newGitHubAPI serves the API with a GitHub App whose one installation (two
// repositories) the fake's signed-in GitHub user can access.
func newGitHubAPI(t *testing.T, opts ...func(*Options)) testAPI {
	t.Helper()
	gh := testutil.NewFakeGitHub(t, testutil.GitHubUser{ID: 5, Login: "octo"})
	gh.EnableApp(t)
	gh.SetInstallation(testutil.FakeInstallation{ID: 77, Account: "acme-gh", Users: []int64{5}, Repos: []testutil.FakeRepo{
		{ID: 1, FullName: "acme-gh/web", DefaultBranch: "main", Branches: map[string]string{"main": testutil.TestSHA, "feature": strings.Repeat("f", 40)}},
		{ID: 2, FullName: "acme-gh/api", DefaultBranch: "main"},
	}})
	a := newTestAPI(t, gh, opts...)
	a.gh = gh
	return a
}

// location parses a redirect's Location header.
func location(t *testing.T, rec interface{ Header() http.Header }) *url.URL {
	t.Helper()
	u, err := url.Parse(rec.Header().Get("Location"))
	if err != nil {
		t.Fatal(err)
	}
	return u
}

// connect walks the browser through the whole install flow and returns the
// final redirect.
func (a testAPI) connect(t *testing.T, u user) *url.URL {
	t.Helper()
	start := a.do(t, req{method: "GET", path: "/v1/orgs/acme/github/install", session: u.session})
	if start.Code != http.StatusFound {
		t.Fatalf("start: %d %s", start.Code, start.Body)
	}
	installPage := location(t, start)
	if !strings.HasPrefix(installPage.String(), a.gh.URL+"/apps/"+testutil.FakeAppSlug+"/installations/new?") {
		t.Fatalf("install page = %s", installPage)
	}
	state := cookie(t, start, githubapp.StateCookie)

	// GitHub sends the browser to the setup URL after the install.
	setup := a.do(t, req{
		method: "GET", session: u.session, cookies: []*http.Cookie{state},
		path: "/v1/github/setup?installation_id=77&setup_action=install&state=" + installPage.Query().Get("state"),
	})
	authorize := location(t, setup)
	if setup.Code != http.StatusFound || !strings.HasPrefix(authorize.String(), a.gh.URL+"/login/oauth/authorize?") {
		t.Fatalf("setup: %d → %s", setup.Code, authorize)
	}
	if got := authorize.Query().Get("redirect_uri"); got != origin+"/api/v1/github/install/callback" {
		t.Errorf("redirect_uri = %s", got)
	}
	cb := a.gh.Authorize(t, authorize.String())
	done := a.do(t, req{
		method: "GET", session: u.session, cookies: []*http.Cookie{cookie(t, setup, githubapp.StateCookie)},
		path: "/v1/github/install/callback?" + cb.Encode(),
	})
	if done.Code != http.StatusFound || cookie(t, done, githubapp.StateCookie).MaxAge >= 0 {
		t.Fatalf("callback: %d, state cookie not cleared", done.Code)
	}
	return location(t, done)
}

func TestConnectGitHub(t *testing.T) {
	t.Parallel()
	a := newGitHubAPI(t)
	owner, member := a.newUser(t, "owner@example.com"), a.newUser(t, "member@example.com")
	o := a.createOrg(t, owner)
	a.join(t, o.Id.String(), member, store.MemberRoleMember)

	if got := a.as(t, member, req{method: "GET", path: "/v1/orgs/acme/github/install"}); got != http.StatusForbidden {
		t.Errorf("member starting an install: %d, want 403", got)
	}
	if got := a.connect(t, owner).String(); got != origin+"/acme/settings/github?github=connected" {
		t.Fatalf("landed on %s", got)
	}

	var repos []Repo
	rec := a.do(t, req{method: "GET", path: "/v1/orgs/acme/repos", session: member.session})
	if json.Unmarshal(rec.Body.Bytes(), &repos) != nil || len(repos) != 2 || repos[0].FullName != "acme-gh/api" || !repos[0].Enabled {
		t.Fatalf("repos = %d %s", rec.Code, rec.Body)
	}
	var insts []GitHubInstallation
	rec = a.do(t, req{method: "GET", path: "/v1/orgs/acme/github/installations", session: member.session})
	if json.Unmarshal(rec.Body.Bytes(), &insts) != nil || len(insts) != 1 || insts[0].AccountLogin != "acme-gh" || insts[0].Suspended {
		t.Fatalf("installations = %d %s", rec.Code, rec.Body)
	}

	toggle := req{method: "PATCH", path: "/v1/orgs/acme/repos/" + repos[0].Id.String(), body: `{"enabled":false}`}
	if got := a.as(t, member, toggle); got != http.StatusForbidden {
		t.Errorf("member disabling a repo: %d, want 403", got)
	}
	if got := a.as(t, owner, toggle); got != http.StatusOK {
		t.Errorf("owner disabling a repo: %d, want 200", got)
	}
	toggle.path = "/v1/orgs/acme/repos/0190a6a0-0000-7000-8000-000000000000"
	if got := a.as(t, owner, toggle); got != http.StatusNotFound {
		t.Errorf("unknown repo: %d, want 404", got)
	}
}

func TestConnectGitHubFailures(t *testing.T) {
	t.Parallel()
	a := newGitHubAPI(t)
	owner := a.newUser(t, "owner@example.com")
	a.createOrg(t, owner)

	// A setup redirect that did not start here (a forged link, or a
	// repository change made on github.com).
	forged := a.do(t, req{method: "GET", path: "/v1/github/setup?installation_id=77&setup_action=install&state=x", session: owner.session})
	if forged.Code != http.StatusFound || location(t, forged).String() != origin+"/?error=github_install" {
		t.Errorf("forged setup: %d → %s", forged.Code, location(t, forged))
	}
	update := a.do(t, req{method: "GET", path: "/v1/github/setup?installation_id=77&setup_action=update", session: owner.session})
	if location(t, update).String() != origin+"/" {
		t.Errorf("update: → %s", location(t, update))
	}
	if got := a.do(t, req{method: "GET", path: "/v1/github/setup?installation_id=77&setup_action=install"}).Code; got != http.StatusUnauthorized {
		t.Errorf("setup without a session: %d", got)
	}

	// The fake's GitHub user cannot see this installation.
	a.gh.SetInstallation(testutil.FakeInstallation{ID: 77, Account: "victim"})
	if got := a.connect(t, owner).String(); got != origin+"/acme/settings/github?error=github_install" {
		t.Errorf("someone else's installation: landed on %s", got)
	}
	var repos []Repo
	rec := a.do(t, req{method: "GET", path: "/v1/orgs/acme/repos", session: owner.session})
	if json.Unmarshal(rec.Body.Bytes(), &repos) != nil || len(repos) != 0 {
		t.Errorf("repos connected anyway: %s", rec.Body)
	}
}

func TestGitHubDisabledEndpoints(t *testing.T) {
	t.Parallel()
	a := newTestAPI(t, nil)
	owner := a.newUser(t, "owner@example.com")
	a.createOrg(t, owner)
	wantProblem(t, a.do(t, req{method: "GET", path: "/v1/orgs/acme/github/install", session: owner.session}), http.StatusNotFound)
	wantProblem(t, a.do(t, req{method: "POST", path: "/v1/github/webhook", body: `{}`}), http.StatusNotFound)
}

func TestWebhookHTTP(t *testing.T) {
	t.Parallel()
	a := newGitHubAPI(t)
	body := `{"zen":"Design for failure."}`
	hook := func(sig, delivery, payload string) req {
		return req{method: "POST", path: "/v1/github/webhook", body: payload, header: map[string]string{
			github.EventHeader: "ping", github.DeliveryHeader: delivery, github.SignatureHeader: sig,
		}}
	}
	sig := testutil.SignWebhook([]byte(body))
	if rec := a.do(t, hook(sig, "d1", body)); rec.Code != http.StatusAccepted {
		t.Errorf("signed ping: %d %s", rec.Code, rec.Body)
	}
	wantProblem(t, a.do(t, hook("sha256=00", "d2", body)), http.StatusUnauthorized)
	wantProblem(t, a.do(t, hook(sig, "", body)), http.StatusBadRequest)

	big := strings.Repeat("x", github.MaxWebhookBody+1)
	wantProblem(t, a.do(t, hook(testutil.SignWebhook([]byte(big)), "d3", big)), http.StatusRequestEntityTooLarge)
	// The webhook's raised body limit applies to it alone.
	wantProblem(t, a.do(t, req{method: "POST", path: "/v1/auth/magic-link", body: strings.Repeat("x", 2<<20)}), http.StatusBadRequest)
}
