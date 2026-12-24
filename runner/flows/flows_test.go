package flows

import (
	"archive/tar"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/august-dev/august/runner/boot"
	"github.com/august-dev/august/runner/client"
	"github.com/august-dev/august/runner/llm"
	"github.com/august-dev/august/runner/result"
	"github.com/august-dev/august/runner/sandbox"
)

// fakeSandbox records what the phase asks of it and answers the agent's
// exec with exit and its CopyOut with out (a tar of the output directory).
type fakeSandbox struct {
	sandbox.Sandbox // unused methods panic
	mu              sync.Mutex
	started         []sandbox.ContainerSpec
	removed         []string
	job             []byte
	exec            sandbox.ExecSpec
	exit            int
	timedOut        bool
	out             []byte
}

func (f *fakeSandbox) Start(_ context.Context, c sandbox.ContainerSpec) (sandbox.Container, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.started = append(f.started, c)
	return sandbox.Container{ID: c.Name, Name: c.Name}, nil
}

func (f *fakeSandbox) CopyIn(_ context.Context, _ sandbox.Container, _ string, r io.Reader) error {
	tr := tar.NewReader(r)
	if _, err := tr.Next(); err != nil {
		return err
	}
	b, err := io.ReadAll(tr)
	f.job = b
	return err
}

func (f *fakeSandbox) Exec(_ context.Context, _ sandbox.Container, e sandbox.ExecSpec) (sandbox.ExecResult, error) {
	f.exec = e
	_, _ = io.WriteString(e.Stdout, "agent log line\n")
	return sandbox.ExecResult{ExitCode: f.exit, TimedOut: f.timedOut}, nil
}

func (f *fakeSandbox) CopyOut(context.Context, sandbox.Container, string) (io.ReadCloser, error) {
	return io.NopCloser(bytes.NewReader(f.out)), nil
}

func (f *fakeSandbox) Remove(_ context.Context, c sandbox.Container) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.removed = append(f.removed, c.Name)
	return nil
}

// png is the smallest file result.ImageType takes for a PNG.
var png = []byte("\x89PNG\r\n\x1a\n" + strings.Repeat("\x00", 24))

type entry struct {
	name string
	body []byte
	link bool
}

// outTar is what CopyOut of the output directory gives: entries under its
// base name.
func outTar(t *testing.T, res any, files ...entry) []byte {
	t.Helper()
	b, err := json.Marshal(res)
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	_ = tw.WriteHeader(&tar.Header{Name: "august-out/", Typeflag: tar.TypeDir, Mode: 0o755})
	for _, e := range append([]entry{{name: resultFile, body: b}}, files...) {
		h := &tar.Header{Name: "august-out/" + e.name, Typeflag: tar.TypeReg, Mode: 0o644, Size: int64(len(e.body))}
		if e.link {
			h = &tar.Header{Name: "august-out/" + e.name, Typeflag: tar.TypeSymlink, Linkname: "/etc/passwd"}
		}
		if err := tw.WriteHeader(h); err != nil {
			t.Fatal(err)
		}
		_, _ = tw.Write(e.body)
	}
	_ = tw.Close()
	return buf.Bytes()
}

func replayFlow(name string) client.ReplayFlow {
	return client.ReplayFlow{FlowId: uuid.New(), VersionId: uuid.New(), Name: name, Slug: name, Version: 1, Steps: client.FlowSteps{}, CoverageFiles: client.CoverageFiles{}}
}

// agentStepJSON is a step result as the agent writes it.
func agentStepJSON(code, status, shot, errText string) map[string]any {
	s := map[string]any{"action": "click", "code": code, "status": status, "duration_ms": 5}
	if shot != "" {
		s["screenshot"] = shot
	}
	if errText != "" {
		s["error"] = errText
	}
	return s
}

func TestRunSkipsWithNothingToDo(t *testing.T) {
	t.Parallel()
	sb := &fakeSandbox{}
	o, err := Run(t.Context(), sb, Request{Explore: &Explore{MaxFlows: 3}}) // explore without a model
	if err != nil {
		t.Fatal(err)
	}
	if o.Event.Status != client.PhaseStatusSkipped || len(sb.started) != 0 {
		t.Errorf("Run = %+v, started %v; want skipped, nothing started", o.Event, sb.started)
	}
}

// replayed is TestRunReplays's setup: a passing and a failing flow, plus
// a flow not asked for and artifacts the phase must refuse.
type replayed struct {
	sb           *fakeSandbox
	o            *Outcome
	dir          string
	works, fails client.ReplayFlow
}

func runReplays(t *testing.T) replayed {
	t.Helper()
	works, fails, other := replayFlow("Sign in"), replayFlow("Checkout"), replayFlow("not asked for")
	res := map[string]any{"replays": []any{
		map[string]any{
			"flow_id": works.FlowId, "version_id": works.VersionId, "name": works.Name,
			"report": map[string]any{
				"flow_version_id": works.VersionId, "mode": "replay", "status": "passed", "duration_ms": 10,
				"artifacts": []any{uuid.New()}, // not the agent's to say
				"steps":     []any{agentStepJSON("await page.goto('/')", "passed", "replay-001/step-001.png", "")},
			},
			"coverage":  []string{"webpack://app/./src/login.tsx"},
			"artifacts": []any{map[string]any{"kind": "video", "path": "replay-001/video.webm", "content_type": "text/html"}},
		},
		map[string]any{
			"flow_id": fails.FlowId, "version_id": fails.VersionId, "name": fails.Name,
			"report": map[string]any{
				"flow_version_id": fails.VersionId, "mode": "replay", "status": "failed", "duration_ms": 10,
				"steps": []any{
					agentStepJSON("await page.goto('/cart')", "passed", "", ""),
					agentStepJSON("await page.getByRole('button', { name: 'Pay' }).click()", "failed", "replay-002/step-002.png", "Timeout"),
				},
			},
			"reproduction": map[string]any{"attempts": 1, "failures": 1},
			"artifacts": []any{
				map[string]any{"kind": "trace", "path": "replay-002/trace.zip"},
				map[string]any{"kind": "log", "path": "../../etc/passwd"},           // outside the output
				map[string]any{"kind": "log", "path": "replay-002/console.log"},     // empty
				map[string]any{"kind": "report", "path": "replay-002/trace.zip"},    // not a kind the agent writes
				map[string]any{"kind": "screenshot", "path": "replay-002/fake.png"}, // not an image
			},
		},
		map[string]any{"flow_id": other.FlowId, "version_id": other.VersionId, "name": other.Name, "error": "ignored"},
	}}
	sb := &fakeSandbox{out: outTar(t, res,
		entry{name: "replay-001/step-001.png", body: png},
		entry{name: "replay-001/video.webm", body: []byte("webm")},
		entry{name: "replay-002/step-002.png", body: png},
		entry{name: "replay-002/trace.zip", body: []byte("zip")},
		entry{name: "replay-002/console.log"},
		entry{name: "replay-002/fake.png", body: []byte("<html>")},
	)}
	dir := t.TempDir()
	o, err := Run(t.Context(), sb, Request{
		AgentImage: "agent:test", AppURL: "http://app:3000", OutDir: dir, Coverage: true,
		Users:  []boot.User{{Role: "Admin User", Email: "a@example.com", Password: "pw"}},
		Replay: []client.ReplayFlow{works, fails}, Heal: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(o.Replays) != 2 || len(o.Flows) != 2 {
		t.Fatalf("replays %d, flows %d; want 2 each (the flow not asked for is ignored)", len(o.Replays), len(o.Flows))
	}
	return replayed{sb: sb, o: o, dir: dir, works: works, fails: fails}
}

func TestRunReplaysJob(t *testing.T) {
	t.Parallel()
	r := runReplays(t)
	var j map[string]any
	if err := json.Unmarshal(r.sb.job, &j); err != nil {
		t.Fatal(err)
	}
	if j["heal"] != false || j["llm"] != nil || j["coverage"] != true {
		t.Errorf("job heal/llm/coverage = %v/%v/%v; want no healing without a model, coverage on", j["heal"], j["llm"], j["coverage"])
	}
	if vars := j["vars"].(map[string]any); vars["admin_user_email"] != "a@example.com" || vars["admin_user_password"] != "pw" {
		t.Errorf("job vars = %v", vars)
	}
	if _, ok := r.sb.exec.Env[tokenEnv]; ok {
		t.Error("the agent got a gateway token without a model")
	}
	if len(r.sb.removed) != 1 || r.sb.removed[0] != agentName {
		t.Errorf("removed %v; want the agent", r.sb.removed)
	}
	if e := r.o.Event; e.Status != client.PhaseStatusFailed || (*e.Summary)["failed"] != 1 || (*e.Summary)["passed"] != 1 {
		t.Errorf("event = %+v", e)
	}
}

func TestRunReplaysFiles(t *testing.T) {
	t.Parallel()
	r := runReplays(t)
	kinds := map[client.ArtifactKind]int{}
	for _, f := range r.o.Files {
		kinds[f.Kind]++
		if !strings.HasPrefix(f.Path, r.dir+string(filepath.Separator)) {
			t.Errorf("file %s is outside the output", f.Path)
		}
		if f.Kind == client.ArtifactKindVideo && f.ContentType != "video/webm" {
			t.Errorf("video content type %q: the agent's claim must not be used", f.ContentType)
		}
	}
	if kinds[client.ArtifactKindVideo] != 1 || kinds[client.ArtifactKindTrace] != 1 || len(r.o.Files) != 2 {
		t.Errorf("files = %+v; want the video and the trace only", r.o.Files)
	}
}

func TestRunReplaysFinding(t *testing.T) {
	t.Parallel()
	r := runReplays(t)
	if len(r.o.Findings) != 1 {
		t.Fatalf("findings = %+v; want one", r.o.Findings)
	}
	f := r.o.Findings[0]
	if f.Kind != client.FindingKindBug || f.Severity != client.SeverityHigh || *f.Location.FlowId != r.fails.FlowId || *f.Location.StepIndex != 2 {
		t.Errorf("finding = %+v", f.NewFinding)
	}
	if f.Reproduction == nil || f.Reproduction.Failures != 1 || !strings.Contains(*f.Detail, "Timeout") {
		t.Errorf("finding's reproduction %+v, detail %q", f.Reproduction, *f.Detail)
	}
	if len(f.EvidenceFiles) != 1 || f.EvidenceFiles[0] != filepath.Join(r.dir, "replay-002", "step-002.png") {
		t.Errorf("evidence = %v; want the failing step's screenshot", f.EvidenceFiles)
	}
}

func TestReplayReport(t *testing.T) {
	t.Parallel()
	r := runReplays(t)
	shot := filepath.Join(r.dir, "replay-001", "step-001.png")
	video := filepath.Join(r.dir, "replay-001", "video.webm")
	id, videoID := uuid.New(), uuid.New()
	rep := r.o.Replays[0].Report(map[string]uuid.UUID{shot: id, video: videoID}, []string{"src/login.tsx"})
	if rep.Artifacts == nil || !slices.Equal(*rep.Artifacts, []uuid.UUID{videoID}) {
		t.Errorf("recordings = %v, want the video's ID", rep.Artifacts)
	}
	if rep.FlowVersionId != r.works.VersionId || *rep.Steps[0].Screenshot != id || (*rep.CoverageFiles)[0] != "src/login.tsx" {
		t.Errorf("report = %+v", rep)
	}
	if c := r.o.Replays[0].Coverage; len(c) != 1 || c[0] != "webpack://app/./src/login.tsx" {
		t.Errorf("coverage = %v", c)
	}
	if rep := r.o.Replays[1].Report(nil, nil); rep.Steps[1].Screenshot != nil || rep.CoverageFiles != nil || rep.Artifacts != nil {
		t.Errorf("a report without uploads = %+v", rep)
	}
}

// runExplore runs a self-hosted job: the customer's key, exploring.
func runExplore(t *testing.T) (*fakeSandbox, *Outcome) {
	t.Helper()
	sb := &fakeSandbox{out: outTar(t, map[string]any{
		"replays": []any{},
		"explore": map[string]any{
			"drafts": []any{map[string]any{"name": "Open projects", "description": "d", "script": "test()", "steps": []any{}}},
			"runs": []any{map[string]any{
				"report": map[string]any{
					"mode": "replay", "status": "passed", "duration_ms": 10, // the mode is not the agent's to say
					"steps": []any{agentStepJSON("await page.goto('/')", "passed", "explore-001/step-000.png", "")},
				},
				"artifacts": []any{
					map[string]any{"kind": "video", "path": "explore-001/video.webm"},
					map[string]any{"kind": "screenshot", "path": "explore-001/step-000.png"},
				},
			}},
			"issues": []any{map[string]any{"title": "Broken  link", "severity": "nonsense", "detail": "404", "url": "http://app:3000/a?b=1", "steps": []any{}, "screenshot": "issue-001.png"}},
			"stop":   "time",
		},
	},
		entry{name: "explore-001/step-000.png", body: png},
		entry{name: "explore-001/video.webm", body: []byte("webm")},
		entry{name: "issue-001.png", body: png},
	)}
	provider, err := llm.NewProvider(llm.Settings{Key: "sk-customer"})
	if err != nil {
		t.Fatal(err)
	}
	o, err := Run(t.Context(), sb, Request{
		AgentImage: "agent:test", ToolImage: "runner:test", AppURL: "http://app:3000", OutDir: t.TempDir(),
		Explore: &Explore{MaxFlows: 2},
		LLM:     &LLM{Provider: provider, BudgetUSD: "2", APIURL: "https://ignored"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(sb.started) != 2 || sb.started[0].Name != gatewayName || sb.started[1].Name != agentName {
		t.Fatalf("started %+v; want the gateway, then the agent", sb.started)
	}
	return sb, o
}

// TestRunCrawl checks that the controls the agent tried and what broke
// reach the outcome without a model, bounded, and that an agent killed
// halfway keeps what it had saved.
func TestRunCrawl(t *testing.T) {
	t.Parallel()
	issue := func(title string, failures int) map[string]any {
		return map[string]any{
			"title": title, "severity": "high", "detail": "It broke.", "url": "http://app:3000/a", "steps": []any{},
			"reproduction": map[string]any{"attempts": 1, "failures": failures},
		}
	}
	sb := &fakeSandbox{timedOut: true, out: outTar(t, map[string]any{
		"replays": []any{},
		"crawl": map[string]any{
			"controls": []any{
				map[string]any{"name": "Save", "role": "button", "page": "/a", "outcome": "worked"},
				map[string]any{"name": "Docs", "role": "link", "page": "/a", "outcome": "skipped", "note": "leads outside the app"},
				map[string]any{"name": "Forged", "role": "button", "page": "/a", "outcome": "<b>"},
			},
			"issues": []any{issue("POST /save answered 500", 1), issue("Uncaught error: once", 0)},
			"stop":   "done",
		},
		"api": map[string]any{
			"routes": []any{
				map[string]any{"route": "POST /api/save", "kind": "request", "tried": 9, "outcome": "failed"},
				map[string]any{"route": "say", "kind": "message", "tried": 0, "outcome": "skipped", "note": "time ran out"},
				map[string]any{"route": "forged", "kind": "<b>", "outcome": "held"},
			},
			"issues": []any{
				map[string]any{"title": "DELETE /a works without signing in", "severity": "medium", "url": "http://app:3000/a"},
				map[string]any{"title": "move can stop the whole app", "severity": "high", "url": "http://app:3000", "confidence": 1},
			},
			"stop": "stopped",
		},
	})}
	o, err := Run(t.Context(), sb, Request{
		AgentImage: "agent:test", AppURL: "http://app:3000", OutDir: t.TempDir(), Crawl: true, API: true, IgnorePaths: []string{"/admin/**"},
	})
	if err != nil {
		t.Fatal(err)
	}
	var j job
	if err := json.Unmarshal(sb.job, &j); err != nil || !j.Crawl || !j.API || len(j.IgnorePaths) != 1 {
		t.Errorf("job = %s (%v); want a crawl that leaves /admin alone", sb.job, err)
	}
	checkTried(t, o)
	var got []string
	for _, f := range o.Findings {
		got = append(got, fmt.Sprintf("%s %.1f", f.Title, f.Confidence))
	}
	if want := []string{
		"POST /save answered 500 0.9", "Uncaught error: once 0.5",
		"DELETE /a works without signing in 0.5", "move can stop the whole app 0.9", "The test agent did not finish 1.0",
	}; !slices.Equal(got, want) {
		t.Errorf("findings = %q; want %q", got, want)
	}
}

// checkTried checks the controls and routes of TestRunCrawl's outcome: those
// with an unknown outcome or kind are gone, the rest is counted.
func checkTried(t *testing.T, o *Outcome) {
	t.Helper()
	if len(o.Controls) != 2 || result.Tried(o.Controls) != 1 {
		t.Errorf("controls = %+v; want the two with a known outcome, one tried", o.Controls)
	}
	if len(o.Routes) != 2 {
		t.Errorf("routes = %+v; want the two of a known kind", o.Routes)
	}
	sum := *o.Event.Summary
	if sum["controls_found"] != 2 || sum["controls_tried"] != 1 || sum[ControlsKey] == nil || sum[RoutesKey] == nil || sum["routes_checked"] != 1 || o.Event.Status != client.PhaseStatusFailed {
		t.Errorf("event = %+v", o.Event)
	}
}

// TestRunOutOfTime checks that the agent is told to stop before it would be
// killed, and that a run it could not finish says so.
func TestRunOutOfTime(t *testing.T) {
	t.Parallel()
	sb, o := runExplore(t)
	var j job
	if err := json.Unmarshal(sb.job, &j); err != nil {
		t.Fatal(err)
	}
	if limit := time.Duration(j.TimeLimitMs) * time.Millisecond; limit != 14*time.Minute || limit >= sb.exec.Timeout {
		t.Errorf("time limit = %s of %s; want 14m0s, before the agent is killed", limit, sb.exec.Timeout)
	}
	if !slices.ContainsFunc(o.Findings, func(f result.Finding) bool { return f.Title == "Exploring ran out of time" }) {
		t.Errorf("findings = %+v; want one saying time ran out", o.Findings)
	}
	if len(o.Drafts) != 1 {
		t.Errorf("%d drafts; want what was recorded kept", len(o.Drafts))
	}
}

func TestRunSelfHostedGateway(t *testing.T) {
	t.Parallel()
	sb, _ := runExplore(t)
	gw, agent := sb.started[0], sb.started[1]
	token := sb.exec.Env[tokenEnv]
	if gw.Env[llm.EnvKey] != "sk-customer" || token == "" || gw.Env[llm.GatewayTokenEnv] != token {
		t.Errorf("gateway env = %v, agent token %q", gw.Env, token)
	}
	if strings.Contains(string(sb.job), "sk-customer") || strings.Contains(string(sb.job), token) || len(agent.Env) != 0 {
		t.Error("the key or the token reached the agent's job or container")
	}
	var j job
	if err := json.Unmarshal(sb.job, &j); err != nil {
		t.Fatal(err)
	}
	if j.LLM == nil || j.LLM.APIURL != "http://llm:8080" || j.LLM.RunID != gatewayLocal || j.Explore == nil || j.Explore.MaxFlows != 2 {
		t.Errorf("job = %+v", j)
	}
}

func TestRunExploreOutcome(t *testing.T) {
	t.Parallel()
	_, o := runExplore(t)
	if len(o.Drafts) != 1 || len(o.Findings) != 2 {
		t.Fatalf("drafts %v, findings %+v", o.Drafts, o.Findings)
	}
	f := o.Findings[0]
	if f.Severity != client.SeverityMedium || f.Confidence != 0.5 || f.Title != "Broken link" || *f.Location.Url != "http://app:3000/a?b=1" {
		t.Errorf("issue finding = %+v", f.NewFinding)
	}
	if len(f.EvidenceFiles) != 1 || filepath.Base(f.EvidenceFiles[0]) != "issue-001.png" {
		t.Errorf("issue evidence = %v; want its screenshot", f.EvidenceFiles)
	}
	if o.Event.Status != client.PhaseStatusFailed {
		t.Errorf("event = %+v", o.Event)
	}
}

func TestRunExploreRecordings(t *testing.T) {
	t.Parallel()
	_, o := runExplore(t)
	if len(o.Drafts) != 1 || o.Drafts[0].Run == nil {
		t.Fatalf("drafts = %+v; want one with its recording", o.Drafts)
	}
	// Everything the draft and the issue show is among the files to upload.
	ids := map[string]uuid.UUID{}
	for _, f := range o.Files {
		ids[f.Path] = uuid.New()
	}
	run := *o.Drafts[0].Run
	run.VersionID = uuid.New() // as saving the draft gives it
	rep := run.Report(ids, nil)
	if rep.Mode != client.FlowRunModeExplore || rep.FlowVersionId != run.VersionID || rep.Status != client.FlowRunStatusPassed {
		t.Errorf("report = %+v", rep)
	}
	if len(rep.Steps) != 1 || rep.Steps[0].Screenshot == nil || rep.Artifacts == nil || len(*rep.Artifacts) != 1 {
		t.Errorf("report = %+v; want the step's screenshot and the video", rep)
	}
	if len(o.Flows) != 1 || !o.Flows[0].Draft || o.Flows[0].Steps[0].Screenshot == "" {
		t.Errorf("flows = %+v; want the draft in the local report", o.Flows)
	}
	if len(o.Replays) != 0 {
		t.Errorf("replays = %+v; exploring is none", o.Replays)
	}
}

func TestRunAgentFailures(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		sb   *fakeSandbox
		want string
	}{
		{"exit code", &fakeSandbox{exit: 3}, "exited with code 3"},
		{"no result", &fakeSandbox{out: func() []byte {
			var buf bytes.Buffer
			tw := tar.NewWriter(&buf)
			_ = tw.Close()
			return buf.Bytes()
		}()}, "wrote no result.json"},
		{"a link", &fakeSandbox{out: outTar(t, map[string]any{}, entry{name: "x", link: true})}, "only files and directories"},
		{"bad json", &fakeSandbox{out: func() []byte {
			var buf bytes.Buffer
			tw := tar.NewWriter(&buf)
			_ = tw.WriteHeader(&tar.Header{Name: "august-out/" + resultFile, Typeflag: tar.TypeReg, Mode: 0o644, Size: 1})
			_, _ = tw.Write([]byte("{"))
			_ = tw.Close()
			return buf.Bytes()
		}()}, "not valid"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			o, err := Run(t.Context(), tt.sb, Request{AgentImage: "a", OutDir: t.TempDir(), Replay: []client.ReplayFlow{replayFlow("f")}})
			if err != nil {
				t.Fatal(err)
			}
			if len(o.Findings) != 1 || o.Findings[0].Kind != client.FindingKindInfo || !strings.Contains(*o.Findings[0].Detail, tt.want) ||
				!strings.Contains(*o.Findings[0].Detail, "agent log line") {
				t.Errorf("findings = %+v; want one info finding saying %q with the log", o.Findings, tt.want)
			}
		})
	}
}

func TestExtractStaysInside(t *testing.T) {
	t.Parallel()
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	_ = tw.WriteHeader(&tar.Header{Name: "august-out/../../escape", Typeflag: tar.TypeReg, Mode: 0o644, Size: 1})
	_, _ = tw.Write([]byte("x"))
	_ = tw.Close()
	dir := t.TempDir()
	if err := extract(tar.NewReader(&buf), filepath.Join(dir, "out")); err == nil {
		t.Error("extract wrote outside its directory")
	}
	if _, err := os.Stat(filepath.Join(dir, "escape")); err == nil {
		t.Error("the file escaped")
	}
}

func TestURLPath(t *testing.T) {
	t.Parallel()
	for in, want := range map[string]string{
		"http://app:3000/a/b?x=1#y": "/a/b",
		"https://host":              "/",
		"/rel?q":                    "/rel",
		"":                          "",
	} {
		if got := urlPath(in); got != want {
			t.Errorf("urlPath(%q) = %q, want %q", in, got, want)
		}
	}
}
