package api

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/august-dev/august/backend/internal/store"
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

func TestRepoSetup(t *testing.T) {
	t.Parallel()
	a := newGitHubAPI(t)
	owner := a.newUser(t, "owner@example.com")
	a.createOrg(t, owner)
	path := a.setupPath(t, owner)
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
