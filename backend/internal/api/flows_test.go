package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/august-dev/august/backend/internal/store"
	"github.com/august-dev/august/backend/internal/testutil"
)

// signUpSteps are a recorded flow's steps as the agent sends them.
const signUpSteps = `[{"action":"goto","url":"/signup"},` +
	`{"action":"fill","target":{"kind":"label","value":"Email"},"value":"{{email}}"},` +
	`{"action":"click","target":{"kind":"role","value":"button","name":"Sign up"}}]`

// draft is a FlowDraft named name with steps.
func draft(name, steps string) string {
	return `{"name":"` + name + `","description":"Create an account","steps":` + steps + `,"script":"test(\"` + name + `\")"}`
}

// flowsEnv is a runnerEnv with a member (who may approve), a run of acme's
// other repository and a run of another org.
type flowsEnv struct {
	runnerEnv
	member     user
	sibling    store.Run // a booting run of acme-gh/api
	foreign    store.Run // a booting run of another org's repository
	tokS, tokF string
}

func newFlowsEnv(t *testing.T) flowsEnv {
	t.Helper()
	e := flowsEnv{runnerEnv: newRunnerEnv(t)}
	e.member = e.newUser(t, "member@example.com")
	e.join(t, e.a.OrgID.String(), e.member, store.MemberRoleMember)
	e.sibling, e.tokS = e.bootRun(t, testutil.Fixture{Org: store.Org{ID: e.a.OrgID}, Repo: store.Repo{ID: e.api.Id}}.PushRun())
	e.foreign, e.tokF = e.bootRun(t, testutil.NewFixture(t, e.db, "globex", 9001).PushRun())
	return e
}

// decode fails the test unless rec has status want, and decodes its body into out.
func decode[T any](t *testing.T, rec *httptest.ResponseRecorder, want int, out *T) *T {
	t.Helper()
	res := rec.Result()
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode != want || json.NewDecoder(res.Body).Decode(out) != nil {
		t.Fatalf("got %d, want %d with a %T", res.StatusCode, want, *out)
	}
	return out
}

// saveDrafts uploads drafts as run a's runner and returns the versions.
func (e flowsEnv) saveDrafts(t *testing.T, drafts ...string) []FlowVersion {
	t.Helper()
	rec := e.call(t, e.tokA, e.a, "POST", "/flow-drafts", `{"drafts":[`+strings.Join(drafts, ",")+`]}`, "")
	return decode(t, rec, http.StatusOK, &RunnerFlowVersions{}).Versions
}

// approve approves version v of flow as u and returns the status.
func (e flowsEnv) approve(t *testing.T, u user, v FlowVersion) int {
	t.Helper()
	return e.as(t, u, req{method: "POST", path: "/v1/orgs/acme/flows/" + v.FlowId.String() + "/versions/" + strconv.Itoa(int(v.Version)) + "/approve"})
}

// sameJSON fails unless got and want are the same JSON value.
func sameJSON(t *testing.T, got any, want string) {
	t.Helper()
	b, err := json.Marshal(got)
	if err != nil {
		t.Fatal(err)
	}
	var g, w any
	if json.Unmarshal(b, &g) != nil || json.Unmarshal([]byte(want), &w) != nil || !reflect.DeepEqual(g, w) {
		t.Errorf("got %s, want %s", b, want)
	}
}

func TestRunnerFlowDrafts(t *testing.T) {
	t.Parallel()
	e := newFlowsEnv(t)
	vs := e.saveDrafts(t, draft("Sign up", signUpSteps))
	v := vs[0]
	if len(vs) != 1 || v.Version != 1 || v.Status != FlowVersionStatusDraft || *v.CreatedFromRunId != e.a.ID || v.Script != `test("Sign up")` {
		t.Fatalf("draft = %+v", vs)
	}
	sameJSON(t, v.Steps, signUpSteps)

	// The same flow again (any run, any key) is the same version; new steps are a new one.
	rec := e.call(t, e.tokB, e.b, "POST", "/flow-drafts", `{"drafts":[`+draft("Sign up", signUpSteps)+`]}`, "")
	if again := decode(t, rec, http.StatusOK, &RunnerFlowVersions{}).Versions; again[0].Id != v.Id {
		t.Errorf("an unchanged draft made version %d", again[0].Version)
	}
	if v2 := e.saveDrafts(t, draft("Sign-up!", `[{"action":"goto","url":"/register"}]`))[0]; v2.FlowId != v.FlowId || v2.Version != 2 {
		t.Errorf("changed steps = %+v, want version 2 of the same flow", v2)
	}

	goto1 := `{"action":"goto","url":"/"}`
	for name, body := range map[string]string{
		"unknown action":  draft("x", `[{"action":"eval","url":"/"}]`),
		"extra property":  draft("x", `[{"action":"goto","url":"/","code":"alert(1)"}]`),
		"no target":       draft("x", `[{"action":"click"}]`),
		"unknown locator": draft("x", `[{"action":"click","target":{"kind":"xpath","value":"//a"}}]`),
		"no steps":        draft("x", `[]`),
		"empty name":      draft("", `[`+goto1+`]`),
		"too many steps":  draft("x", `[`+strings.Repeat(goto1+",", 100)+goto1+`]`),
		"too many drafts": strings.Repeat(draft("x", `[`+goto1+`]`)+",", 8) + draft("x", `[`+goto1+`]`),
	} {
		rec := e.call(t, e.tokA, e.a, "POST", "/flow-drafts", `{"drafts":[`+body+`]}`, "")
		if rec.Code != http.StatusUnprocessableEntity {
			t.Errorf("%s: %d %s", name, rec.Code, rec.Body)
		}
	}
	if got := e.replayFlows(t, e.tokA, e.a); len(got) != 0 {
		t.Errorf("drafts replayed before approval: %+v", got)
	}
}

// healedBody is a HealedVersion of signUpSteps whose button was renamed.
var healedBody = `{"steps":` + strings.Replace(signUpSteps, `"name":"Sign up"`, `"name":"Create account"`, 1) + `,"script":"test()"}`

// replayFlows returns what run's runner would replay.
func (e flowsEnv) replayFlows(t *testing.T, tok string, run store.Run) []ReplayFlow {
	t.Helper()
	return decode(t, e.call(t, tok, run, "GET", "/flows", "", ""), http.StatusOK, &ReplayFlows{}).Flows
}

func TestApproveAndReplayFlows(t *testing.T) {
	t.Parallel()
	e := newFlowsEnv(t)
	v1 := e.saveDrafts(t, draft("Sign up", signUpSteps))[0]
	outsider := e.newUser(t, "outsider@example.com")
	for u, want := range map[*user]int{&e.viewer: http.StatusForbidden, &outsider: http.StatusNotFound, &e.member: http.StatusOK} {
		if got := e.approve(t, *u, v1); got != want {
			t.Errorf("approve as %s: %d, want %d", u.id, got, want)
		}
	}
	replay := e.replayFlows(t, e.tokA, e.a)
	if len(replay) != 1 || replay[0].VersionId != v1.Id || replay[0].Slug != "sign-up" || replay[0].Name != "Sign up" {
		t.Fatalf("replay = %+v", replay)
	}
	sameJSON(t, replay[0].Steps, signUpSteps)
	for name, r := range map[string]struct {
		tok string
		run store.Run
	}{"another org's": {e.tokF, e.foreign}, "another repository's": {e.tokS, e.sibling}} {
		if got := e.replayFlows(t, r.tok, r.run); len(got) != 0 {
			t.Errorf("%s run sees acme-gh/web's flows: %+v", name, got)
		}
		if rec := e.call(t, r.tok, r.run, "POST", "/flow-versions/"+v1.Id.String()+"/healed", healedBody, ""); rec.Code != http.StatusNotFound {
			t.Errorf("%s run healing acme-gh/web's version: %d", name, rec.Code)
		}
	}
}

// wantAwaitingReview fails unless a viewer sees approved v1 and healed v2
// awaiting review.
func (e flowsEnv) wantAwaitingReview(t *testing.T, v1, v2 FlowVersion) {
	t.Helper()
	var flows []Flow
	rec := e.do(t, req{method: "GET", path: "/v1/orgs/acme/flows?repo_id=" + e.web.Id.String(), session: e.viewer.session})
	if decode(t, rec, http.StatusOK, &flows); len(flows) != 1 || flows[0].LatestVersion != 2 || *flows[0].ApprovedVersion != 1 || flows[0].PendingReview != 1 || flows[0].LastRun != nil {
		t.Fatalf("flows = %+v", flows)
	}
	var versions []FlowVersion
	rec = e.do(t, req{method: "GET", path: "/v1/orgs/acme/flows/" + v1.FlowId.String() + "/versions", session: e.viewer.session})
	if decode(t, rec, http.StatusOK, &versions); len(versions) != 2 || versions[0].Id != v2.Id || versions[1].Status != FlowVersionStatusApproved {
		t.Fatalf("versions = %+v", versions)
	}
}

func TestHealAndReapproveFlow(t *testing.T) {
	t.Parallel()
	e := newFlowsEnv(t)
	v1 := e.saveDrafts(t, draft("Sign up", signUpSteps))[0]
	if got := e.approve(t, e.member, v1); got != http.StatusOK {
		t.Fatalf("approve: %d", got)
	}
	rec := e.call(t, e.tokA, e.a, "POST", "/flow-versions/"+v1.Id.String()+"/healed", healedBody, "heal-1")
	v2 := *decode(t, rec, http.StatusOK, &FlowVersion{})
	if v2.Status != FlowVersionStatusHealed || v2.Version != 2 || *v2.HealedFrom != v1.Id || v2.Description != v1.Description {
		t.Fatalf("healed = %+v", v2)
	}
	e.wantAwaitingReview(t, v1, v2)

	// Approving the healed version retires the old one, for good.
	for i, tc := range []struct {
		v    FlowVersion
		want int
	}{{v2, http.StatusOK}, {v1, http.StatusConflict}, {v2, http.StatusOK}} {
		if got := e.approve(t, e.owner, tc.v); got != tc.want {
			t.Errorf("approval %d: %d, want %d", i, got, tc.want)
		}
	}
	if replay := e.replayFlows(t, e.tokA, e.a); len(replay) != 1 || replay[0].VersionId != v2.Id {
		t.Errorf("replay after approving the healed version = %+v", replay)
	}
}

func TestExportFlowVersion(t *testing.T) {
	t.Parallel()
	e := newFlowsEnv(t)
	v := e.saveDrafts(t, draft("Sign up", signUpSteps))[0]
	path := "/v1/orgs/acme/flows/" + v.FlowId.String() + "/versions/"
	rec := e.do(t, req{method: "GET", path: path + "1/export", session: e.viewer.session})
	if rec.Code != http.StatusOK || rec.Body.String() != `test("Sign up")` ||
		rec.Header().Get("Content-Disposition") != "attachment; filename=sign-up.v1.spec.ts" ||
		rec.Header().Get("Content-Type") != "text/plain; charset=utf-8" || rec.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Fatalf("export: %d %v %s", rec.Code, rec.Header(), rec.Body)
	}
	outsider := e.newUser(t, "outsider@example.com")
	rec = e.call(t, e.tokF, e.foreign, "POST", "/flow-drafts", `{"drafts":[`+draft("Sign up", signUpSteps)+`]}`, "")
	theirs := decode(t, rec, http.StatusOK, &RunnerFlowVersions{}).Versions[0]
	if got := e.approve(t, e.owner, theirs); got != http.StatusNotFound {
		t.Errorf("acme's owner approving another org's flow: %d", got)
	}
	foreign := "/v1/orgs/acme/flows/" + theirs.FlowId.String() + "/versions"
	for name, r := range map[string]req{
		"another org's flow":     {method: "GET", path: foreign + "/1/export", session: e.owner.session},
		"another org's versions": {method: "GET", path: foreign, session: e.owner.session},
		"unknown version":        {method: "GET", path: path + "2/export", session: e.viewer.session},
		"unknown flow":           {method: "GET", path: "/v1/orgs/acme/flows/" + v.Id.String() + "/versions/1/export", session: e.viewer.session},
		"outsider":               {method: "GET", path: path + "1/export", session: outsider.session},
		"outsider's list":        {method: "GET", path: path, session: outsider.session},
		"unknown versions":       {method: "GET", path: "/v1/orgs/acme/flows/" + v.Id.String() + "/versions", session: e.viewer.session},
	} {
		if rec := e.do(t, r); rec.Code != http.StatusNotFound {
			t.Errorf("%s: %d", name, rec.Code)
		}
	}
}

// wantLastRun checks that the library shows id, a healing play that failed,
// as its one flow's last run.
func (e flowsEnv) wantLastRun(t *testing.T, id uuid.UUID) {
	t.Helper()
	flows := *viewerGet(t, e.runsEnv, "/v1/orgs/acme/flows", &[]Flow{})
	if len(flows) != 1 || flows[0].LastRun == nil {
		t.Fatalf("flows = %+v, want one with its last run", flows)
	}
	if l := *flows[0].LastRun; l.FlowRunId != id || l.RunId != e.a.ID || l.Version != 1 || l.Mode != FlowRunModeHeal || l.Status != FlowRunStatusFailed {
		t.Errorf("last run = %+v", l)
	}
}

// wantRecorded checks what the dashboard reads of TestRunnerFlowRun's flow
// run, whose screenshot shot doubles as its recording.
func (e flowsEnv) wantRecorded(t *testing.T, id uuid.UUID, shot Artifact) {
	t.Helper()
	path := runPath(e.a) + "/flow-runs/"
	got := viewerGet(t, e.runsEnv, path+id.String(), &RunFlowDetail{})
	if got.Flow.Id != id || got.Flow.FlowName != "Sign up" || len(got.Steps) != 2 || len(got.Artifacts) != 1 || got.Artifacts[0].Id != shot.Id {
		t.Fatalf("flow run = %+v", got)
	}
	first, last := got.Steps[0], got.Steps[1]
	if first.Screenshot == nil || *first.Screenshot != shot.Id || first.HealedFrom != nil || first.DurationMs != 300 {
		t.Errorf("first step = %+v", first)
	}
	if deref(last.Error) != "timeout" || last.HealedFrom == nil || last.HealedFrom.Value != "Sign up" || last.Status != StepStatusFailed {
		t.Errorf("last step = %+v", last)
	}
}

func TestRunnerFlowRun(t *testing.T) {
	t.Parallel()
	e := newFlowsEnv(t)
	v := e.saveDrafts(t, draft("Sign up", signUpSteps))[0]
	own := e.upload(t, e.tokA, e.a, "\x89PNG a")
	stolen := e.upload(t, e.tokB, e.b, "\x89PNG b")
	report := func(version, shot, status, action string) string {
		return `{"flow_version_id":"` + version + `","mode":"heal","status":"` + status + `","duration_ms":1200,"steps":[` +
			`{"action":"goto","code":"await page.goto(\"/signup\");","status":"passed","duration_ms":300,"screenshot":"` + shot + `"},` +
			`{"action":"` + action + `","code":"await page.getByRole(\"button\").click();","status":"failed","duration_ms":900,` +
			`"error":"timeout","healed_from":{"kind":"text","value":"Sign up"}}],"artifacts":["` + shot + `"]}`
	}
	ok := report(v.Id.String(), own.Id.String(), "failed", "click")
	rec := e.call(t, e.tokA, e.a, "POST", "/flow-runs", ok, "fr-1")
	fr := decode(t, rec, http.StatusCreated, &FlowRun{})
	if fr.RunId != e.a.ID || fr.FlowVersionId != v.Id || fr.Mode != FlowRunModeHeal || fr.Status != FlowRunStatusFailed || fr.DurationMs != 1200 {
		t.Fatalf("flow run = %+v", fr)
	}
	if again := e.call(t, e.tokA, e.a, "POST", "/flow-runs", ok, "fr-1"); again.Header().Get(replayedHeader) != "true" || again.Body.String() != rec.Body.String() {
		t.Errorf("a retry must replay: %d %s", again.Code, again.Body)
	}
	e.wantRecorded(t, fr.Id, own)
	e.wantLastRun(t, fr.Id)
	if code := e.as(t, e.viewer, req{method: "GET", path: runPath(e.b) + "/flow-runs/" + fr.Id.String()}); code != http.StatusNotFound {
		t.Errorf("the flow run under another run: %d, want 404", code)
	}

	for name, tc := range map[string]struct {
		tok  string
		run  store.Run
		body string
		want int
	}{
		"another run's screenshot":  {e.tokA, e.a, report(v.Id.String(), stolen.Id.String(), "failed", "click"), http.StatusUnprocessableEntity},
		"another org's run":         {e.tokF, e.foreign, report(v.Id.String(), stolen.Id.String(), "failed", "click"), http.StatusNotFound},
		"another repository's run":  {e.tokS, e.sibling, report(v.Id.String(), stolen.Id.String(), "failed", "click"), http.StatusNotFound},
		"an unknown version":        {e.tokA, e.a, report(own.Id.String(), own.Id.String(), "failed", "click"), http.StatusNotFound},
		"an unfinished flow run":    {e.tokA, e.a, report(v.Id.String(), own.Id.String(), "running", "click"), http.StatusUnprocessableEntity},
		"an action outside the set": {e.tokA, e.a, report(v.Id.String(), own.Id.String(), "failed", "hover"), http.StatusUnprocessableEntity},
		"no token":                  {"", e.a, ok, http.StatusUnauthorized},
	} {
		if rec := e.call(t, tc.tok, tc.run, "POST", "/flow-runs", tc.body, ""); rec.Code != tc.want {
			t.Errorf("%s: %d %s, want %d", name, rec.Code, rec.Body, tc.want)
		}
	}
}

func TestFlowRunCoverage(t *testing.T) {
	t.Parallel()
	e := newFlowsEnv(t)
	v := e.saveDrafts(t, draft("Sign up", signUpSteps))[0]
	if got := e.approve(t, e.member, v); got != http.StatusOK {
		t.Fatalf("approve: %d", got)
	}
	if rec := e.call(t, e.tokA, e.a, "GET", "/flows", "", ""); !strings.Contains(rec.Body.String(), `"coverage_files":[]`) {
		t.Errorf("a version with no coverage yet: %s, want an empty list", rec.Body)
	}
	report := func(mode, status, files string) string {
		cov := ""
		if files != "" {
			cov = `,"coverage_files":` + files
		}
		return `{"flow_version_id":"` + v.Id.String() + `","mode":"` + mode + `","status":"` + status + `","duration_ms":10,"steps":[` +
			`{"action":"goto","code":"await page.goto(\"/signup\");","status":"` + status + `","duration_ms":10}]` + cov + `}`
	}
	for i, body := range []string{
		report("replay", "passed", `["app/signup/page.tsx","src/api.ts"]`), // recorded
		report("replay", "failed", `["partial.ts"]`),                       // ignored: it stopped early
		report("heal", "passed", `["healed.ts"]`),                          // ignored: other steps ran
		report("replay", "passed", ""),                                     // ignored: not measured
	} {
		if rec := e.call(t, e.tokA, e.a, "POST", "/flow-runs", body, ""); rec.Code != http.StatusCreated {
			t.Fatalf("report %d: %d %s", i, rec.Code, rec.Body)
		}
	}
	want := []string{"app/signup/page.tsx", "src/api.ts"}
	if replay := e.replayFlows(t, e.tokA, e.a); len(replay) != 1 || !reflect.DeepEqual(replay[0].CoverageFiles, want) {
		t.Errorf("replay = %+v, want coverage %v", replay, want)
	}
	var versions []FlowVersion
	rec := e.do(t, req{method: "GET", path: "/v1/orgs/acme/flows/" + v.FlowId.String() + "/versions", session: e.viewer.session})
	if decode(t, rec, http.StatusOK, &versions); len(versions) != 1 || !reflect.DeepEqual(versions[0].CoverageFiles, want) {
		t.Errorf("versions = %+v", versions)
	}
	tooLong := `["` + strings.Repeat("a", 1025) + `"]`
	if rec := e.call(t, e.tokA, e.a, "POST", "/flow-runs", report("replay", "passed", tooLong), ""); rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("a path over 1024 characters: %d", rec.Code)
	}
}
