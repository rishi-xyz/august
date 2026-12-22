package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/august-dev/august/backend/internal/store"
	"github.com/august-dev/august/backend/internal/testutil"
)

// setupPath connects GitHub to acme as its owner and returns the setup path
// of acme-gh/web.
func (a testAPI) setupPath(t *testing.T, owner user) string {
	t.Helper()
	a.connect(t, owner)
	var repos []Repo
	rec := a.do(t, req{method: "GET", path: "/v1/orgs/acme/repos", session: owner.session})
	if err := json.Unmarshal(rec.Body.Bytes(), &repos); err != nil || len(repos) != 2 {
		t.Fatalf("repos = %s, %v", rec.Body, err)
	}
	return "/v1/orgs/acme/repos/" + repos[1].Id.String() + "/setup"
}

// newSetupAPI is an API with acme connected to GitHub, its owner and the
// setup path of acme-gh/web.
func newSetupAPI(t *testing.T) (testAPI, user, string) {
	t.Helper()
	a := newGitHubAPI(t)
	owner := a.newUser(t, "owner@example.com")
	a.createOrg(t, owner)
	return a, owner, a.setupPath(t, owner)
}

func TestRepoSetup(t *testing.T) {
	t.Parallel()
	a, owner, path := newSetupAPI(t)
	start := req{method: "POST", path: path}

	if got := a.as(t, owner, req{method: "GET", path: path}); got != http.StatusNotFound {
		t.Errorf("before starting: %d, want 404", got)
	}
	if got := a.as(t, owner, start); got != http.StatusAccepted {
		t.Fatalf("start: %d, want 202", got)
	}
	var s RepoSetup
	rec := a.do(t, req{method: "GET", path: path, session: owner.session})
	if err := json.Unmarshal(rec.Body.Bytes(), &s); err != nil || s.Status != SetupStatusPending || s.Repo.FullName != "acme-gh/web" ||
		s.RepoUrl != a.gh.URL+"/acme-gh/web" || s.Notes == nil || s.Config != nil {
		t.Errorf("setup = %s, %v", rec.Body, err)
	}
	for range 9 {
		if got := a.as(t, owner, start); got != http.StatusAccepted {
			t.Fatalf("restart: %d, want 202", got)
		}
	}
	if got := a.as(t, owner, start); got != http.StatusTooManyRequests {
		t.Errorf("11th proposal in an hour: %d, want 429", got)
	}
}

// TestDryRun: a person boots the proposal they have read, once at a time.
func TestDryRun(t *testing.T) {
	t.Parallel()
	a, owner, path := newSetupAPI(t)
	setup := func() (s RepoSetup) {
		t.Helper()
		rec := a.do(t, req{method: "GET", path: path, session: owner.session})
		if err := json.Unmarshal(rec.Body.Bytes(), &s); err != nil {
			t.Fatalf("setup = %s, %v", rec.Body, err)
		}
		return s
	}
	dry := func(id string) *httptest.ResponseRecorder {
		return a.do(t, req{method: "POST", path: path + "/dry-run", body: `{"setup_id":"` + id + `"}`, session: owner.session, csrf: owner.csrf})
	}
	if got := dry(uuid.NewString()); got.Code != http.StatusNotFound {
		t.Errorf("without a proposal: %d, want 404", got.Code)
	}
	a.as(t, owner, req{method: "POST", path: path})
	s := setup()
	if got := dry(s.Id.String()); got.Code != http.StatusConflict {
		t.Errorf("a pending proposal: %d, want 409", got.Code)
	}
	sha, org := testutil.TestSHA, a.me(t, owner.session).Orgs[0].Id
	if n, err := a.db.FinishRepoSetup(t.Context(), store.FinishRepoSetupParams{
		HeadSha: &sha, Config: "version: 1\n", Source: store.SetupSourceAi, Notes: []byte("[]"), Warnings: []string{}, Secrets: []string{}, OrgID: org, ID: s.Id,
	}); err != nil || n != 1 {
		t.Fatal(n, err)
	}
	rec := dry(s.Id.String())
	var run Run
	if err := json.Unmarshal(rec.Body.Bytes(), &run); err != nil || rec.Code != http.StatusCreated || !run.DryRun ||
		run.HeadSha != sha || run.Trigger != RunTriggerManual || run.Status != RunStatusQueued {
		t.Fatalf("dry run: %d %s, %v", rec.Code, rec.Body, err)
	}
	if got := setup().DryRun; got == nil || got.Id != run.Id {
		t.Errorf("the setup's dry run = %+v, want %s", got, run.Id)
	}
	if got := dry(s.Id.String()); got.Code != http.StatusConflict {
		t.Errorf("a second one meanwhile: %d, want 409", got.Code)
	}
}

// TestRepoAdminAccess: only those who manage repositories reach a
// repository's setup and secrets.
func TestRepoAdminAccess(t *testing.T) {
	t.Parallel()
	a := newGitHubAPI(t)
	owner, member, other := a.newUser(t, "owner@example.com"), a.newUser(t, "member@example.com"), a.newUser(t, "other@example.com")
	o := a.createOrg(t, owner)
	a.join(t, o.Id.String(), member, store.MemberRoleMember)
	path := a.setupPath(t, owner)
	secrets := strings.TrimSuffix(path, "/setup") + "/secrets"
	for _, r := range []req{
		{method: "GET", path: path},
		{method: "POST", path: path},
		{method: "POST", path: path + "/dry-run", body: `{"setup_id":"0190a6a0-0000-7000-8000-000000000000"}`},
		{method: "GET", path: secrets},
		{method: "PUT", path: secrets + "/KEY", body: `{"value":"v"}`},
		{method: "DELETE", path: secrets + "/KEY"},
	} {
		if got := a.as(t, member, r); got != http.StatusForbidden {
			t.Errorf("member %s %s: %d, want 403", r.method, r.path, got)
		}
		if got := a.as(t, other, r); got != http.StatusNotFound {
			t.Errorf("non-member %s %s: %d, want 404", r.method, r.path, got)
		}
	}
	unknown := req{method: "POST", path: "/v1/orgs/acme/repos/0190a6a0-0000-7000-8000-000000000000/setup"}
	if got := a.as(t, owner, unknown); got != http.StatusNotFound {
		t.Errorf("unknown repo: %d, want 404", got)
	}
}
