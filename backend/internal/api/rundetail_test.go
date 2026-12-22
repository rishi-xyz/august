package api

import (
	"bufio"
	"context"
	"encoding/json"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/august-dev/august/backend/internal/auth"
	"github.com/august-dev/august/backend/internal/httpx"
	"github.com/august-dev/august/backend/internal/store"
)

// runPath is the API path of a run of acme.
func runPath(run store.Run) string { return "/v1/orgs/acme/runs/" + run.ID.String() }

// viewerGet reads path as the viewer into out.
func viewerGet[T any](t *testing.T, e runsEnv, path string, out *T) *T {
	t.Helper()
	return decode(t, e.do(t, req{method: "GET", path: path, session: e.viewer.session}), http.StatusOK, out)
}

func TestRunDetailEmpty(t *testing.T) {
	t.Parallel()
	e := newRunnerEnv(t)
	empty := viewerGet(t, e.runsEnv, runPath(e.b), &RunDetail{})
	if empty.Phases == nil || empty.FlowRuns == nil || len(empty.Phases)+len(empty.FlowRuns) != 0 {
		t.Errorf("a run that reported nothing: %+v", empty)
	}
}

func TestRunDetail(t *testing.T) {
	t.Parallel()
	e := newFlowsEnv(t)
	v := e.saveDrafts(t, draft("Sign up", signUpSteps))[0]
	e.passBoot(t)
	report := `{"flow_version_id":"` + v.Id.String() + `","mode":"heal","status":"passed","duration_ms":1200,"steps":[` +
		`{"action":"goto","code":"a","status":"passed","duration_ms":300},` +
		`{"action":"click","code":"b","status":"passed","duration_ms":900,"healed_from":{"kind":"text","value":"Sign up"}}]}`
	if rec := e.call(t, e.tokA, e.a, "POST", "/flow-runs", report, ""); rec.Code != http.StatusCreated {
		t.Fatalf("flow run: %d %s", rec.Code, rec.Body)
	}
	got := viewerGet(t, e.runsEnv, runPath(e.a), &RunDetail{})
	if got.RepoUrl != e.gh.URL+"/acme-gh/web" {
		t.Errorf("repo URL = %q", got.RepoUrl)
	}
	if len(got.Phases) != 1 || len(got.FlowRuns) != 1 || got.Run.Status != RunStatusTesting {
		t.Fatalf("detail = %+v", got)
	}
	if p := got.Phases[0]; p.Phase != PhaseBoot || p.Status != PhaseStatusPassed || p.FinishedAt == nil || p.Summary["seconds"] != 12.0 {
		t.Errorf("phase = %+v", p)
	}
	if f := got.FlowRuns[0]; f.FlowName != "Sign up" || f.FlowVersion != 1 || f.Steps != 2 || f.HealedSteps != 1 || f.Mode != FlowRunModeHeal {
		t.Errorf("flow run = %+v", f)
	}
}

// reportFindings reports a bug with a screenshot, a known bug and a slow page
// for run a, and returns the screenshot and the findings as the API lists them.
func (e runnerEnv) reportFindings(t *testing.T) (Artifact, []Finding) {
	t.Helper()
	e.passBoot(t)
	shot := e.upload(t, e.tokA, e.a, "\x89PNG a")
	low := `{"phase":"quality","kind":"quality","severity":"low","title":"Slow page","fingerprint":"fp-slow","confidence":0.5,"location":{"url":"/home"}}`
	known := `{"phase":"flows","kind":"bug","severity":"medium","title":"Known","fingerprint":"fp-known","confidence":1}`
	withShot := bug[:len(bug)-1] + `,"evidence":["` + shot.Id.String() + `"],"reproduction":{"attempts":2,"failures":2}}`
	if rec := e.call(t, e.tokA, e.a, "POST", "/results", `{"findings":[`+low+`,`+withShot+`,`+known+`]}`, ""); rec.Code != http.StatusOK {
		t.Fatalf("results: %d %s", rec.Code, rec.Body)
	}
	got := *viewerGet(t, e.runsEnv, runPath(e.a)+"/findings", &[]Finding{})
	if len(got) != 3 || got[0].Title != "Checkout fails" || got[2].Title != "Slow page" {
		t.Fatalf("findings = %+v", got)
	}
	return shot, got
}

func TestRunFindings(t *testing.T) {
	t.Parallel()
	e := newRunnerEnv(t)
	shot, got := e.reportFindings(t)
	if f := got[0]; f.Evidence == nil || len(*f.Evidence) != 1 || (*f.Evidence)[0] != shot.Id || f.Reproduction == nil || f.Reproduction.Failures != 2 || !f.IsNew {
		t.Errorf("the bug = %+v", f)
	}
	if f := got[2]; f.Evidence != nil || f.Location == nil || deref(f.Location.Url) != "/home" {
		t.Errorf("the slow page = %+v", f)
	}
}

// TestRunFindingCounts: triage suppresses one finding and finds another in
// the baseline; the list counts only what is left.
func TestRunFindingCounts(t *testing.T) {
	t.Parallel()
	e := newRunnerEnv(t)
	_, got := e.reportFindings(t)
	for _, f := range got[1:] {
		p := store.TriageFindingParams{OrgID: e.a.OrgID, ID: f.Id, Kind: store.FindingKind(f.Kind), Severity: store.Severity(f.Severity), Status: store.FindingStatusOpen}
		if f.Title == "Slow page" {
			p.Status, p.IsNew = store.FindingStatusNotABug, true
		}
		if err := e.db.TriageFinding(t.Context(), p); err != nil {
			t.Fatal(err)
		}
	}
	page := viewerGet(t, e.runsEnv, "/v1/orgs/acme/runs?status=triaging", &RunPage{})
	if len(page.Runs) != 1 || page.Runs[0].Id != e.a.ID || page.Runs[0].Findings != 2 || page.Runs[0].NewFindings != 1 {
		t.Errorf("triaging runs = %+v", page.Runs)
	}
	if got := e.as(t, e.viewer, req{method: "GET", path: "/v1/orgs/acme/runs?status=nope"}); got != http.StatusBadRequest {
		t.Errorf("unknown status: %d, want 400", got)
	}
}

// TestRunReadsAreScoped: another org's run, or none, is 404 on every read.
func TestRunReadsAreScoped(t *testing.T) {
	t.Parallel()
	e := newFlowsEnv(t)
	for _, run := range []store.Run{e.foreign, {ID: uuid.New()}} {
		for _, sub := range []string{"", "/findings", "/events"} {
			if got := e.as(t, e.viewer, req{method: "GET", path: runPath(run) + sub}); got != http.StatusNotFound {
				t.Errorf("GET run%s: %d, want 404", sub, got)
			}
		}
	}
	if got := e.as(t, user{}, req{method: "GET", path: runPath(e.a) + "/events"}); got != http.StatusUnauthorized {
		t.Errorf("events without a session: %d, want 401", got)
	}
}

// stream opens run a's event stream on a real server whose read and write
// timeouts are far shorter than the stream lasts. The function it returns
// reads the next event; ok is false once the stream ended.
func (e runnerEnv) stream(t *testing.T, lastID string) (next func() (id string, ev RunEvent, ok bool), stop context.CancelFunc) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	srv := httpx.NewServer("", e.h)
	srv.ReadTimeout, srv.WriteTimeout = 300*time.Millisecond, 300*time.Millisecond
	ctx, stop := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { done <- httpx.Serve(ctx, srv, ln, slog.New(slog.DiscardHandler)) }()
	t.Cleanup(func() {
		stop()
		if err := <-done; err != nil {
			t.Errorf("shutdown with a stream open: %v", err)
		}
	})
	hr, _ := http.NewRequestWithContext(t.Context(), http.MethodGet, "http://"+ln.Addr().String()+runPath(e.a)+"/events", http.NoBody)
	hr.AddCookie(&http.Cookie{Name: auth.SessionCookie, Value: e.viewer.session})
	hr.Header.Set("Last-Event-ID", lastID)
	res, err := http.DefaultClient.Do(hr)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = res.Body.Close() })
	if ct := res.Header.Get("Content-Type"); res.StatusCode != http.StatusOK || ct != "text/event-stream" {
		t.Fatalf("stream: %d %s", res.StatusCode, ct)
	}
	lines := bufio.NewScanner(res.Body)
	return func() (id string, ev RunEvent, ok bool) {
		for lines.Scan() {
			if v, found := strings.CutPrefix(lines.Text(), "id: "); found {
				id = v
			}
			if v, found := strings.CutPrefix(lines.Text(), "data: "); found {
				return id, ev, json.Unmarshal([]byte(v), &ev) == nil
			}
		}
		if err := lines.Err(); err != nil {
			t.Errorf("the stream broke off: %v", err)
		}
		return "", ev, false
	}, stop
}

func TestRunEvents(t *testing.T) {
	t.Parallel()
	e := newRunnerEnv(t)
	next, _ := e.stream(t, "")
	if _, ev, ok := next(); !ok || ev.Status != RunStatusBooting || ev.Finished {
		t.Fatalf("on connecting: %+v, %v", ev, ok)
	}
	time.Sleep(700 * time.Millisecond) // past both server timeouts
	e.passBoot(t)
	id, ev, ok := next()
	if !ok || ev.Status != RunStatusTesting {
		t.Fatalf("after boot: %+v, %v", ev, ok)
	}

	again, _ := e.stream(t, id) // knows this state already, so it hears only the next
	if got := e.as(t, e.owner, req{method: "POST", path: runPath(e.a) + "/cancel"}); got != http.StatusOK {
		t.Fatalf("cancel: %d", got)
	}
	for name, read := range map[string]func() (string, RunEvent, bool){"open": next, "resumed": again} {
		if _, ev, ok := read(); !ok || ev.Status != RunStatusCanceled || !ev.Finished {
			t.Errorf("%s stream after cancel: %+v, %v", name, ev, ok)
		}
		if _, ev, ok := read(); ok {
			t.Errorf("%s stream went on after the end: %+v", name, ev)
		}
	}
}

// TestRunEventsDrain: a server shutting down ends its streams at once
// instead of waiting for them.
func TestRunEventsDrain(t *testing.T) {
	t.Parallel()
	e := newRunnerEnv(t)
	next, stop := e.stream(t, "")
	if _, _, ok := next(); !ok {
		t.Fatal("no first event")
	}
	start := time.Now()
	stop()
	if _, ev, ok := next(); ok {
		t.Errorf("an event after shutdown: %+v", ev)
	}
	if took := time.Since(start); took > 5*time.Second {
		t.Errorf("the stream ended %s after shutdown began", took)
	}
}
