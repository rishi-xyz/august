package pipeline

import (
	"encoding/json"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/august-dev/august/runner/client"
	"github.com/august-dev/august/runner/config"
	"github.com/august-dev/august/runner/flows"
	"github.com/august-dev/august/runner/htmlreport"
	"github.com/august-dev/august/runner/sandbox/docker/dockertest"
	"github.com/august-dev/august/runner/sandbox/sandboxtest"
	"github.com/august-dev/august/runner/testbox"
	"github.com/august-dev/august/runner/upload"
)

// junit is a report with one passing and one failing test.
const junit = `<testsuite name="s" tests="2" failures="1">` +
	`<testcase classname="cart" name="adds an item"/>` +
	`<testcase classname="cart" name="removes an item"><failure message="expected 0, got 1"/></testcase>` +
	`</testsuite>`

// app is a busybox app serving /health, whose test suite writes junit.
func app(t *testing.T) *os.Root {
	t.Helper()
	return testbox.Checkout(t, map[string]string{
		"Dockerfile": "FROM busybox:1.37.0\nRUN mkdir /www && echo ok > /www/health\nWORKDIR /www\n" +
			"CMD [\"sh\", \"-c\", \"httpd -f -p $PORT -h /www\"]\n",
		"report.xml": junit,
	})
}

// cfg tests app with its suite and no scanners (their images are large;
// runner/security tests them), and no crawl: it needs the agent's image,
// and runner/flows tests it.
func cfg() config.Config {
	off := false
	return config.Config{
		Version: config.Version,
		App: config.App{
			Build: config.Build{Dockerfile: "Dockerfile"}, Port: 8080,
			Health: config.Health{Path: "/health", Timeout: config.Duration(time.Minute)},
		},
		Tests:    []config.Suite{{Name: "unit", Run: "echo '" + junit + "' > report.xml", Report: config.Report{Format: "junit", Path: "report.xml"}}},
		Flows:    config.Flows{Crawl: config.Switch{Enabled: &off}, API: config.Switch{Enabled: &off}},
		Security: config.Security{Static: &off, Dynamic: config.DynamicOff},
	}
}

func options(t *testing.T, c config.Config) Options {
	t.Helper()
	return Options{
		Root: app(t), Config: c, OutDir: filepath.Join(t.TempDir(), "out"), Provider: sandboxtest.Waiting(testbox.Provider(t)),
		RunnerImage: dockertest.RunnerImage(t), AgentImage: "august-agent:unused",
		Register: &client.RegisterRun{Repo: "acme/shop", Branch: "main", HeadSha: strings.Repeat("a", 40), Trigger: client.RunTriggerPush},
	}
}

func statuses(phases []client.RunnerEvent) map[client.Phase]client.PhaseStatus {
	out := map[client.Phase]client.PhaseStatus{}
	for _, e := range phases {
		out[e.Phase] = e.Status
	}
	return out
}

// TestRunLocal runs the whole pipeline without a token: the app boots,
// its failing test fails the run, and the report is written.
func TestRunLocal(t *testing.T) {
	t.Parallel()
	o := options(t, cfg())
	res, err := Run(t.Context(), o)
	if err != nil {
		t.Fatal(err)
	}
	if res.Status != StatusFailed || res.Blocker != nil || res.Uploaded != nil {
		t.Errorf("result = %+v; want failed by the test, not blocked, not uploaded", res)
	}
	if res.Report != filepath.Join(o.OutDir, htmlreport.FileName) {
		t.Errorf("report = %q", res.Report)
	}
	page, err := os.ReadFile(res.Report) //nolint:gosec // the test's own output
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"acme/shop", "removes an item"} {
		if !strings.Contains(string(page), want) {
			t.Errorf("the report lacks %q", want)
		}
	}
}

// TestRunPhases checks each phase's status in a local run.
func TestRunPhases(t *testing.T) {
	t.Parallel()
	o := options(t, cfg())
	r := &run{o: o.withDefaults()}
	r.id = uuid.NewString()
	if err := os.MkdirAll(o.OutDir, 0o750); err != nil {
		t.Fatal(err)
	}
	if err := r.test(t.Context()); err != nil {
		t.Fatal(err)
	}
	want := map[client.Phase]client.PhaseStatus{
		client.PhaseBoot: client.PhaseStatusPassed, client.PhaseTests: client.PhaseStatusFailed,
		client.PhaseFlows:          client.PhaseStatusSkipped, // no approved flows without a token, no model
		client.PhaseSecurityStatic: client.PhaseStatusSkipped, client.PhaseSecurityDynamic: client.PhaseStatusSkipped,
	}
	if got := statuses(r.out.Phases); !maps.Equal(got, want) {
		t.Errorf("phases = %v, want %v", got, want)
	}
}

// fakeAPI is the runner protocol: it registers one run, serves config
// (a cloud run's), lists no flows and records what it gets.
type fakeAPI struct {
	mu      sync.Mutex
	run     uuid.UUID
	config  client.RunnerConfig
	paths   []string
	events  []client.RunnerEvent
	results client.RunnerResults
	// saved is each draft's version, runs the flow runs recorded.
	saved []client.FlowVersion
	runs  []client.FlowRunReport
}

func (f *fakeAPI) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.paths = append(f.paths, r.Method+" "+strings.ReplaceAll(r.URL.Path, f.run.String(), "{run}"))
	if r.URL.Path != "/v1/runner/runs" && r.Header.Get("Authorization") != "Bearer run-token" {
		http.Error(w, "no", http.StatusUnauthorized)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	switch {
	case r.URL.Path == "/v1/runner/runs":
		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(client.RegisteredRun{Run: client.Run{Id: f.run}, RunToken: "run-token"})
	case strings.HasSuffix(r.URL.Path, "/config"):
		_ = json.NewEncoder(w).Encode(f.config)
	case strings.HasSuffix(r.URL.Path, "/flows"):
		_ = json.NewEncoder(w).Encode(client.ReplayFlows{Flows: []client.ReplayFlow{}})
	case strings.HasSuffix(r.URL.Path, "/events"):
		var b struct {
			Events []client.RunnerEvent `json:"events"`
		}
		_ = json.NewDecoder(r.Body).Decode(&b)
		f.events = append(f.events, b.Events...)
		w.WriteHeader(http.StatusNoContent)
	case strings.HasSuffix(r.URL.Path, "/results"):
		_ = json.NewDecoder(r.Body).Decode(&f.results)
		_ = json.NewEncoder(w).Encode(client.RunnerOutcome{Status: client.RunStatusBlocked, Findings: 1, NewFindings: 1})
	case strings.HasSuffix(r.URL.Path, "/flow-drafts"):
		_ = json.NewEncoder(w).Encode(client.RunnerFlowVersions{Versions: f.saved})
	case strings.HasSuffix(r.URL.Path, "/flow-runs"):
		var b client.FlowRunReport
		_ = json.NewDecoder(r.Body).Decode(&b)
		f.runs = append(f.runs, b)
		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(client.FlowRun{})
	default:
		http.Error(w, "unexpected", http.StatusNotFound)
	}
}

// TestRunBlockedUploads registers a run whose app is blocked (a secret
// is missing), and sends the blocker as its result.
func TestRunBlockedUploads(t *testing.T) {
	t.Parallel()
	f := &fakeAPI{run: uuid.New()}
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	c := cfg()
	c.App.Secrets = []string{"STRIPE_KEY"}
	o := options(t, c)
	o.Token, o.APIURL = "aug_test", srv.URL
	res, err := Run(t.Context(), o)
	if err != nil {
		t.Fatal(err)
	}
	if res.Status != StatusFailed || res.Blocker == nil || !strings.Contains(res.Blocker.Detail, "STRIPE_KEY") {
		t.Fatalf("result = %+v; want blocked on the missing secret", res)
	}
	if res.Uploaded == nil || res.Uploaded.Status != client.RunStatusBlocked {
		t.Errorf("uploaded = %+v", res.Uploaded)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	const events = "POST /v1/runner/runs/{run}/events"
	want := []string{"POST /v1/runner/runs", events, events, events, "POST /v1/runner/runs/{run}/results"} // booting, failed, and again at the end
	if !slices.Equal(f.paths, want) {
		t.Errorf("requests = %v, want %v", f.paths, want)
	}
	if got := statuses(f.events); got[client.PhaseBoot] != client.PhaseStatusFailed || len(got) != 1 {
		t.Errorf("events = %v; want boot failed only", got)
	}
	if len(f.results.Findings) != 1 || f.results.Findings[0].Kind != client.FindingKindBlocker {
		t.Errorf("results = %+v", f.results)
	}
}

// TestRecordDrafts: a draft's recording goes to the version the draft
// became, and a draft without one is saved all the same.
func TestRecordDrafts(t *testing.T) {
	t.Parallel()
	first, second := client.FlowVersion{Id: uuid.New()}, client.FlowVersion{Id: uuid.New()}
	f := &fakeAPI{run: uuid.New(), saved: []client.FlowVersion{first, second}}
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	sess, err := upload.NewSession(upload.Options{BaseURL: srv.URL}, f.run, "run-token")
	if err != nil {
		t.Fatal(err)
	}
	r := &run{sess: sess}
	out := &flows.Outcome{Drafts: []flows.Draft{{}, {Run: &flows.Replay{}}}}
	if err := r.recordFlows(t.Context(), out); err != nil {
		t.Fatal(err)
	}
	if len(f.runs) != 1 || f.runs[0].FlowVersionId != second.Id {
		t.Errorf("flow runs = %+v; want one, of version %s", f.runs, second.Id)
	}

	f.saved = f.saved[:1]
	if err := r.recordFlows(t.Context(), out); err == nil {
		t.Error("fewer versions than drafts: want an error, not a recording on the wrong version")
	}
}

// TestRunRegisterRefused: nothing is tested when the control plane
// refuses the run.
func TestRunRegisterRefused(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, `{"detail":"no such repository"}`, http.StatusUnprocessableEntity)
	}))
	t.Cleanup(srv.Close)
	res, err := Run(t.Context(), Options{
		Token: "aug_test", APIURL: srv.URL, OutDir: t.TempDir(), Config: cfg(),
		Register: &client.RegisterRun{Repo: "acme/shop"},
	})
	if res != nil || err == nil || !strings.Contains(err.Error(), "register the run") {
		t.Errorf("Run = %+v, %v; want ErrRegister", res, err)
	}
}

func TestImages(t *testing.T) {
	t.Parallel()
	r, a := Images("v1.2.3", func(string) string { return "" })
	if r != ImagePrefix+"/august-runner:v1.2.3" || a != ImagePrefix+"/august-agent:v1.2.3" {
		t.Errorf("Images = %s, %s", r, a)
	}
	env := map[string]string{EnvRunnerImage: "local/runner:dev", EnvAgentImage: "local/agent:dev"}
	if r, a := Images("dev", func(k string) string { return env[k] }); r != "local/runner:dev" || a != "local/agent:dev" {
		t.Errorf("Images with overrides = %s, %s", r, a)
	}
}

func TestRepoFiles(t *testing.T) {
	t.Parallel()
	root := testbox.Checkout(t, map[string]string{
		"src/a.tsx": "", "README.md": "", "node_modules/x/index.js": "", ".git/config": "",
	})
	if got := repoFiles(root); !slices.Equal(got, []string{"README.md", "src/a.tsx"}) {
		t.Errorf("repoFiles = %v", got)
	}
}
