package api

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/august-dev/august/backend/internal/store"
	"github.com/august-dev/august/backend/internal/testutil"
)

// runsEnv is an org "acme" with GitHub connected, an owner and a viewer.
type runsEnv struct {
	testAPI
	owner, viewer user
	web, api      Repo // acme-gh/web has branches main and feature
}

func newRunsEnv(t *testing.T, opts ...func(*Options)) runsEnv {
	t.Helper()
	a := newGitHubAPI(t, opts...)
	e := runsEnv{testAPI: a, owner: a.newUser(t, "owner@example.com"), viewer: a.newUser(t, "viewer@example.com")}
	o := a.createOrg(t, e.owner)
	a.join(t, o.Id.String(), e.viewer, store.MemberRoleViewer)
	a.connect(t, e.owner)
	var repos []Repo
	rec := a.do(t, req{method: "GET", path: "/v1/orgs/acme/repos", session: e.owner.session})
	if json.Unmarshal(rec.Body.Bytes(), &repos) != nil || len(repos) != 2 {
		t.Fatalf("repos: %s", rec.Body)
	}
	e.api, e.web = repos[0], repos[1]
	return e
}

// start starts a manual run as u and returns the response.
func (e runsEnv) start(t *testing.T, u user, repo Repo, body string) (int, Run) {
	t.Helper()
	rec := e.do(t, req{method: "POST", path: "/v1/orgs/acme/repos/" + repo.Id.String() + "/runs", body: body, session: u.session, csrf: u.csrf})
	var r Run
	_ = json.Unmarshal(rec.Body.Bytes(), &r)
	return rec.Code, r
}

func TestStartRun(t *testing.T) {
	t.Parallel()
	e := newRunsEnv(t)
	code, run := e.start(t, e.owner, e.web, `{}`)
	if code != http.StatusCreated || run.Status != RunStatusQueued || run.Trigger != RunTriggerManual || run.Branch != "main" ||
		run.HeadSha != testutil.TestSHA || run.RepoFullName != "acme-gh/web" || run.CostUsd != "0.000000" {
		t.Fatalf("start = %d %+v", code, run)
	}
	if code, run := e.start(t, e.owner, e.web, `{"branch":"feature"}`); code != http.StatusCreated || run.HeadSha != strings.Repeat("f", 40) {
		t.Errorf("feature branch = %d %+v", code, run)
	}
	tests := []struct {
		name string
		as   user
		repo Repo
		body string
		want int
	}{
		{"viewer", e.viewer, e.web, `{}`, http.StatusForbidden},
		{"unknown branch", e.owner, e.web, `{"branch":"nope"}`, http.StatusNotFound},
		{"unknown repo", e.owner, Repo{Id: run.Id}, `{}`, http.StatusNotFound},
	}
	for _, tt := range tests {
		if code, _ := e.start(t, tt.as, tt.repo, tt.body); code != tt.want {
			t.Errorf("%s: %d, want %d", tt.name, code, tt.want)
		}
	}
	if got := e.as(t, e.owner, req{method: "PATCH", path: "/v1/orgs/acme/repos/" + e.web.Id.String(), body: `{"enabled":false}`}); got != http.StatusOK {
		t.Fatal(got)
	}
	if code, _ := e.start(t, e.owner, e.web, `{}`); code != http.StatusConflict {
		t.Errorf("disabled repo: %d, want 409", code)
	}
}

// startRuns starts n manual runs on acme-gh/web and returns their IDs, oldest first.
func (e runsEnv) startRuns(t *testing.T, n int) []string {
	t.Helper()
	var ids []string
	for range n {
		_, r := e.start(t, e.owner, e.web, `{}`)
		ids = append(ids, r.Id.String())
	}
	return ids
}

func TestListRuns(t *testing.T) {
	t.Parallel()
	e := newRunsEnv(t)
	ids := e.startRuns(t, 3)
	page := func(query string) RunPage {
		rec := e.do(t, req{method: "GET", path: "/v1/orgs/acme/runs" + query, session: e.viewer.session})
		var p RunPage
		if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &p) != nil {
			t.Fatalf("list %s: %d %s", query, rec.Code, rec.Body)
		}
		return p
	}
	first := page("?limit=2")
	if len(first.Runs) != 2 || first.Runs[0].Id.String() != ids[2] || first.NextBefore == nil {
		t.Fatalf("first page = %+v", first)
	}
	if last := page("?limit=2&before=" + first.NextBefore.String()); len(last.Runs) != 1 || last.Runs[0].Id.String() != ids[0] || last.NextBefore != nil {
		t.Fatalf("last page = %+v", last)
	}
	if other := page("?repo_id=" + e.api.Id.String()); len(other.Runs) != 0 {
		t.Errorf("acme-gh/api has %d runs, want 0", len(other.Runs))
	}

	if got := e.as(t, e.viewer, req{method: "GET", path: "/v1/orgs/acme/runs/" + ids[0]}); got != http.StatusOK {
		t.Errorf("get: %d", got)
	}
}

func TestCancelRun(t *testing.T) {
	t.Parallel()
	e := newRunsEnv(t)
	ids := e.startRuns(t, 2)
	cancel := req{method: "POST", path: "/v1/orgs/acme/runs/" + ids[0] + "/cancel"}
	if got := e.as(t, e.viewer, cancel); got != http.StatusForbidden {
		t.Errorf("viewer cancel: %d", got)
	}
	rec := e.do(t, req{method: cancel.method, path: cancel.path, session: e.owner.session, csrf: e.owner.csrf})
	var canceled Run
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &canceled) != nil || canceled.Status != RunStatusCanceled || canceled.FinishedAt == nil {
		t.Fatalf("cancel: %d %s", rec.Code, rec.Body)
	}
	if got := e.as(t, e.owner, cancel); got != http.StatusConflict {
		t.Errorf("cancel twice: %d, want 409", got)
	}

	// Another org cannot see or cancel acme's runs.
	outsider := e.newUser(t, "outsider@example.com")
	rec = e.do(t, req{method: "POST", path: "/v1/orgs", body: `{"slug":"other","name":"Other"}`, session: outsider.session, csrf: outsider.csrf})
	if rec.Code != http.StatusCreated {
		t.Fatal(rec.Code)
	}
	for _, r := range []req{
		{method: "GET", path: "/v1/orgs/other/runs/" + ids[1]},
		{method: "POST", path: "/v1/orgs/other/runs/" + ids[1] + "/cancel"},
	} {
		if got := e.as(t, outsider, r); got != http.StatusNotFound {
			t.Errorf("%s %s from another org: %d, want 404", r.method, r.path, got)
		}
	}
}
