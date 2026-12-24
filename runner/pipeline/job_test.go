package pipeline

import (
	"encoding/json"
	"log/slog"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/august-dev/august/runner/client"
	"github.com/august-dev/august/runner/config"
	"github.com/august-dev/august/runner/redact"
	"github.com/august-dev/august/runner/repo"
	"github.com/august-dev/august/runner/result"
	"github.com/august-dev/august/runner/sandbox/docker/dockertest"
	"github.com/august-dev/august/runner/sandbox/sandboxtest"
	"github.com/august-dev/august/runner/testbox"
)

// appYAML is cfg() as august.yml, with explore off too (there is no model).
// Its suite prints the secret STRIPE_KEY and puts it in its report.
const appYAML = `version: 1
app:
  build: {dockerfile: Dockerfile}
  port: 8080
  health: {path: /health, timeout: 1m}
  secrets: [STRIPE_KEY]
tests:
  - name: unit
    run: |
      echo "key $STRIPE_KEY"
      echo '` + junit + `' | sed "s/got 1/got $STRIPE_KEY/" > report.xml
    report: {format: junit, path: report.xml}
flows:
  crawl: {enabled: false}
  api: {enabled: false}
  explore: {enabled: false}
security: {static: false, dynamic: off}
`

// startJob serves a cloud run's API for the commit head of cloneURL and
// returns it with the options for Job.
func startJob(t *testing.T, cloneURL, head string) (*fakeAPI, JobOptions) {
	t.Helper()
	f := &fakeAPI{run: uuid.New()}
	f.config = client.RunnerConfig{
		Repo: "acme/shop", CloneUrl: cloneURL, Secrets: map[string]string{},
		Run: client.Run{Id: f.run, Branch: "main", HeadSha: head, Trigger: client.RunTriggerPush},
	}
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	return f, JobOptions{
		RunID: f.run, Token: "run-token", APIURL: srv.URL, WorkDir: t.TempDir(),
		RunnerImage: "august-runner:unused", AgentImage: "august-agent:unused",
		// The agent never starts here; a gateway host that is a name keeps
		// the sandbox spec valid with an API on 127.0.0.1.
		DevGateway: "host.docker.internal:8080", AllowFileClone: true,
	}
}

// runJob runs o in a real sandbox and checks that it ends as want, with its
// results sent.
func runJob(t *testing.T, o JobOptions, want Status) {
	t.Helper()
	o.Provider, o.RunnerImage = sandboxtest.Waiting(testbox.Provider(t)), dockertest.RunnerImage(t)
	res, err := Job(t.Context(), o)
	if err != nil {
		t.Fatal(err)
	}
	if res.Status != want || res.Blocker != nil || res.Uploaded == nil {
		t.Fatalf("result = %+v (blocker %+v); want %s and uploaded", res, res.Blocker, want)
	}
}

// TestJob runs a cloud run end to end: config with the run token, the
// clone, august.yml from the commit, the pipeline, and results back with
// the same token, without registering.
func TestJob(t *testing.T) {
	t.Parallel()
	url, shas := testbox.Origin(t, map[string]string{
		"Dockerfile": "FROM busybox:1.37.0\nRUN mkdir /www && echo ok > /www/health\nWORKDIR /www\n" +
			"CMD [\"sh\", \"-c\", \"httpd -f -p $PORT -h /www\"]\n",
		"august.yml": appYAML,
	})
	f, o := startJob(t, url, shas[0])
	const secret = "sk_test_made_up"
	f.config.Secrets["STRIPE_KEY"] = secret
	runJob(t, o, StatusFailed)
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, want := range []string{"GET /v1/runner/runs/{run}/config", "GET /v1/runner/runs/{run}/flows", "POST /v1/runner/runs/{run}/results"} {
		if !slices.Contains(f.paths, want) {
			t.Errorf("requests %v lack %s", f.paths, want)
		}
	}
	if slices.Contains(f.paths, "POST /v1/runner/runs") {
		t.Error("a cloud run registered itself")
	}
	if got := statuses(f.events); got[client.PhaseBoot] != client.PhaseStatusPassed || got[client.PhaseTests] != client.PhaseStatusFailed {
		t.Errorf("events = %v", got)
	}
	// Each phase was reported when it started and when it ended, not only
	// at the end, before the results.
	want := []string{
		"boot running", "boot running build", "boot running services", "boot running setup", "boot running start",
		"boot running health", "boot passed", "tests running", "tests failed",
	}
	if live := progress(f.events); !slices.Equal(live[:min(len(want), len(live))], want) {
		t.Errorf("the first events = %v, want %v", live, want)
	}
	sent, err := json.Marshal(f.results)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(sent), secret) || !strings.Contains(string(sent), "got "+redact.Mark) {
		t.Errorf("the results are not redacted: %s", sent)
	}
}

// progress lists events as "phase status", with the boot step if there is one.
func progress(events []client.RunnerEvent) []string {
	var out []string
	for _, e := range events {
		s := string(e.Phase) + " " + string(e.Status)
		if e.Summary != nil {
			if step, ok := (*e.Summary)["step"].(string); ok {
				s += " " + step
			}
		}
		out = append(out, s)
	}
	return out
}

// TestJobDryRun: a dry run boots the august.yml it is given, not the
// commit's, and tests nothing.
func TestJobDryRun(t *testing.T) {
	t.Parallel()
	url, shas := testbox.Origin(t, map[string]string{
		"Dockerfile": "FROM busybox:1.37.0\nCMD [\"sh\", \"-c\", \"mkdir /tmp/www; echo ok > /tmp/www/health; httpd -f -p $PORT -h /tmp/www\"]\n",
		"august.yml": "version: 99\n",
	})
	f, o := startJob(t, url, shas[0])
	yml := strings.Replace(appYAML, "  secrets: [STRIPE_KEY]\n", "", 1)
	f.config.DryRunConfig = &yml
	runJob(t, o, StatusPassed)
	f.mu.Lock()
	defer f.mu.Unlock()
	if got := statuses(f.events); len(got) != 1 || got[client.PhaseBoot] != client.PhaseStatusPassed {
		t.Errorf("phases = %v, want only boot, passed", got)
	}
	if slices.Contains(f.paths, "GET /v1/runner/runs/{run}/flows") || len(f.results.Findings) != 0 {
		t.Errorf("a dry run tested something: %v, %+v", f.paths, f.results.Findings)
	}
}

// TestJobBlocked: a commit that cannot be cloned, or whose august.yml is
// invalid, is the run's blocker; nothing boots.
func TestJobBlocked(t *testing.T) {
	t.Parallel()
	url, shas := testbox.Origin(t, map[string]string{"august.yml": "version: 99\n"})
	for name, c := range map[string]struct {
		url, sha string
		step     result.Step
	}{
		"clone":  {"file:///nonexistent/repo", strings.Repeat("a", 40), result.StepClone},
		"config": {url, shas[0], result.StepConfig},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f, o := startJob(t, c.url, c.sha)
			res, err := Job(t.Context(), o)
			if err != nil {
				t.Fatal(err)
			}
			if res.Blocker == nil || res.Blocker.Step != c.step || res.Uploaded == nil {
				t.Fatalf("result = %+v; want blocked at %s and uploaded", res, c.step)
			}
			f.mu.Lock()
			defer f.mu.Unlock()
			const events = "POST /v1/runner/runs/{run}/events"
			want := []string{"GET /v1/runner/runs/{run}/config", events, events, "POST /v1/runner/runs/{run}/results"} // at once, and again at the end
			if !slices.Equal(f.paths, want) {
				t.Errorf("requests = %v, want %v", f.paths, want)
			}
			if len(f.results.Findings) != 1 || f.results.Findings[0].Kind != client.FindingKindBlocker {
				t.Errorf("results = %+v", f.results)
			}
		})
	}
}

// TestSelector: impact mode diffs the commits when it can, and replays
// every flow when it cannot tell.
func TestSelector(t *testing.T) {
	t.Parallel()
	url, shas := testbox.Origin(t,
		map[string]string{"src/cart.ts": "1", "src/login.ts": "1"},
		map[string]string{"src/cart.ts": "2"})
	head := filepath.Join(t.TempDir(), "repo")
	src := repo.Source{URL: url, SHA: shas[1], AllowFile: true}
	if err := repo.Clone(t.Context(), src, head); err != nil {
		t.Fatal(err)
	}
	flows := []client.ReplayFlow{
		{Name: "cart", Slug: "cart", CoverageFiles: []string{"src/cart.ts"}},
		{Name: "login", Slug: "login", CoverageFiles: []string{"src/login.ts"}},
		{Name: "checkout", Slug: "checkout", CoverageFiles: []string{"src/cart.ts"}},
		{Name: "profile", Slug: "profile", CoverageFiles: []string{"src/login.ts"}},
		{Name: "search", Slug: "search", CoverageFiles: []string{"src/login.ts"}},
	}
	off, bogus := false, strings.Repeat("b", 40)
	log := slog.New(slog.DiscardHandler)
	sel := selector(src, head, &shas[0], config.Flows{Smoke: []string{"login"}}, log)(t.Context(), flows)
	if sel.All || len(sel.Skipped) == 0 {
		t.Errorf("diff selection = %+v; want some flows skipped", sel)
	}
	for name, c := range map[string]struct {
		base *string
		f    config.Flows
		want string
	}{
		"impact off": {&shas[0], config.Flows{Impact: &off}, allImpactOff},
		"no base":    {nil, config.Flows{}, allNoBase},
		"bad base":   {&bogus, config.Flows{}, allNoDiff},
	} {
		if sel := selector(src, head, c.base, c.f, log)(t.Context(), flows); !sel.All || sel.Reason != c.want || len(sel.Run) != len(flows) {
			t.Errorf("%s: selection = %+v; want all, %q", name, sel, c.want)
		}
	}
}
