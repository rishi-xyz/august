package api

import (
	"net/http"
	"testing"

	"github.com/google/uuid"

	"github.com/august-dev/august/backend/internal/store"
	"github.com/august-dev/august/backend/internal/testutil"
)

const findingsPath = "/v1/orgs/acme/findings"

// concluded is run a after triage: its findings, and the screenshot of the
// first, once the run failed.
func (e runnerEnv) concluded(t *testing.T) (Artifact, []Finding) {
	t.Helper()
	shot, fs := e.reportFindings(t)
	q := testutil.NewInserter(t, e.db)
	run := testutil.Reload(t, e.db, e.a)
	for _, to := range []store.RunStatus{store.RunStatusReporting, store.RunStatusFailed} {
		var err error
		if run, err = testutil.Move(t, e.db, q, run, to); err != nil {
			t.Fatal(err)
		}
	}
	return shot, fs
}

// triage sends a decision about finding id as u.
func (e runnerEnv) triage(t *testing.T, u user, id uuid.UUID, decision string) int {
	t.Helper()
	return e.as(t, u, req{method: "PATCH", path: findingsPath, body: `{"finding_ids":["` + id.String() + `"],` + decision + `}`})
}

func TestFindingsInbox(t *testing.T) {
	t.Parallel()
	e := newRunnerEnv(t)
	_, fs := e.concluded(t)
	list := func(query string) *FindingInbox {
		return viewerGet(t, e.runsEnv, findingsPath+query, &FindingInbox{})
	}
	all := list("")
	if all.Total != 3 || len(all.Findings) != 3 || all.Findings[0].Finding.Id != fs[0].Id {
		t.Fatalf("inbox = %+v", all)
	}
	if f := all.Findings[0]; f.RepoId != e.web.Id || f.RepoFullName != "acme-gh/web" || f.Branch != "main" || f.PrNumber != nil {
		t.Errorf("found in %+v", f)
	}
	for query, want := range map[string]int64{
		"?kind=quality": 1, "?repo_id=" + e.web.Id.String(): 3, "?repo_id=" + e.api.Id.String(): 0, "?status=acknowledged": 0,
	} {
		if got := list(query); got.Total != want || int64(len(got.Findings)) != want {
			t.Errorf("%s: %d findings, want %d", query, got.Total, want)
		}
	}
	if got := e.as(t, e.viewer, req{method: "GET", path: findingsPath + "?status=nope"}); got != http.StatusBadRequest {
		t.Errorf("unknown status: %d, want 400", got)
	}
}

// TestAcknowledgeFinding: an acknowledged finding leaves the open ones, but
// its run still counts it.
func TestAcknowledgeFinding(t *testing.T) {
	t.Parallel()
	e := newRunnerEnv(t)
	_, fs := e.concluded(t)
	if got := e.triage(t, e.owner, fs[0].Id, `"status":"acknowledged"`); got != http.StatusNoContent {
		t.Fatalf("acknowledge: %d", got)
	}
	for query, want := range map[string]int64{"": 2, "?status=acknowledged": 1} {
		if got := viewerGet(t, e.runsEnv, findingsPath+query, &FindingInbox{}); got.Total != want {
			t.Errorf("%q: %d findings, want %d", query, got.Total, want)
		}
	}
	if run := viewerGet(t, e.runsEnv, runPath(e.a), &RunDetail{}).Run; run.Findings != 3 {
		t.Errorf("the run counts %d findings, want 3: acknowledged ones are still problems", run.Findings)
	}
}

func TestFindingDetail(t *testing.T) {
	t.Parallel()
	e := newRunnerEnv(t)
	shot, fs := e.concluded(t)
	path := findingsPath + "/" + fs[0].Id.String()
	got := viewerGet(t, e.runsEnv, path, &FindingDetail{})
	if got.Found.Finding.Title != "Checkout fails" || len(got.Evidence) != 1 || got.Evidence[0].Id != shot.Id || got.Suppression != nil {
		t.Errorf("finding = %+v", got)
	}
	if len(got.History) != 1 || got.History[0].RunId != e.a.ID || got.History[0].Status != FindingStatusOpen {
		t.Errorf("history = %+v", got.History)
	}
	if code := e.triage(t, e.owner, fs[0].Id, `"status":"not_a_bug","scope":"finding","reason":"by design"`); code != http.StatusNoContent {
		t.Fatalf("not a bug: %d", code)
	}
	got = viewerGet(t, e.runsEnv, path, &FindingDetail{})
	if s := got.Suppression; s == nil || s.Scope != SuppressionScopeFingerprint || s.Reason != "by design" || got.Found.Finding.Status != FindingStatusNotABug {
		t.Errorf("suppressed finding = %+v", got)
	}
	if code := e.as(t, e.viewer, req{method: "GET", path: findingsPath + "/" + uuid.NewString()}); code != http.StatusNotFound {
		t.Errorf("no such finding: %d, want 404", code)
	}
}

func TestTriageFindingsRefuses(t *testing.T) {
	t.Parallel()
	e := newRunnerEnv(t)
	_, fs := e.reportFindings(t) // run a is still being triaged
	if got := e.triage(t, e.owner, fs[0].Id, `"status":"acknowledged"`); got != http.StatusConflict {
		t.Errorf("a run still going: %d, want 409", got)
	}
	if got := e.triage(t, e.viewer, fs[0].Id, `"status":"acknowledged"`); got != http.StatusForbidden {
		t.Errorf("a viewer: %d, want 403", got)
	}
	if got := e.triage(t, e.owner, uuid.New(), `"status":"acknowledged"`); got != http.StatusNotFound {
		t.Errorf("no such finding: %d, want 404", got)
	}
	for _, body := range []string{`"status":"fixed"`, `"status":"not_a_bug"`, `"status":"not_a_bug","scope":"flow"`} {
		if got := e.triage(t, e.owner, fs[0].Id, body); got != http.StatusBadRequest {
			t.Errorf("%s: %d, want 400", body, got)
		}
	}
}
