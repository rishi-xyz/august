package githubapp_test

import (
	"reflect"
	"strings"
	"testing"

	"github.com/august-dev/august/backend/internal/orchestrator"
	"github.com/august-dev/august/backend/internal/store"
	"github.com/august-dev/august/backend/internal/testutil"
)

// report runs one report of run.
func (e env) report(t *testing.T, run store.Run) {
	t.Helper()
	if err := e.svc.Report(t.Context(), run.OrgID, run.ID); err != nil {
		t.Fatalf("Report: %v", err)
	}
}

// finish moves run through the working states to end.
func (e env) finish(t *testing.T, run store.Run, end store.RunStatus) store.Run {
	t.Helper()
	for _, to := range []store.RunStatus{store.RunStatusBooting, store.RunStatusTesting, store.RunStatusTriaging, store.RunStatusReporting, end} {
		var err error
		if run, err = testutil.Move(t, e.store, e.jobs, run, to); err != nil {
			t.Fatal(err)
		}
	}
	return run
}

// prRun opens PR 7 (or pushes to it) and returns its newest run.
func (e env) prRun(t *testing.T, action string) store.Run {
	t.Helper()
	if err := e.send(t, "pull_request", pullRequest(action, false, 1)); err != nil {
		t.Fatal(err)
	}
	return e.runs(t)[0]
}

func (e env) addFinding(t *testing.T, run store.Run, sev store.Severity, title, location string) {
	t.Helper()
	_, err := e.store.CreateFinding(t.Context(), store.CreateFindingParams{
		OrgID: run.OrgID, RepoID: run.RepoID, RunID: run.ID, Phase: store.PhaseSecurityStatic, Kind: store.FindingKindSecurity,
		Severity: sev, Title: title, Fingerprint: title, Location: []byte(location), ReproSteps: []string{}, Confidence: 1, IsNew: true,
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestReportCheckRun(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	if err := e.install(t, e.user); err != nil {
		t.Fatal(err)
	}
	run := e.prRun(t, "opened")
	e.report(t, run)
	e.report(t, run) // a retry updates; it does not create a second Check Run
	c := e.onlyCheckRun(t)
	want := testutil.FakeCheckRun{
		ID: c.ID, Repo: webRepo, Name: "August", HeadSHA: sha2, ExternalID: run.ID.String(), Status: "queued", Updates: 1,
		DetailsURL: "https://app.example.com/acme/runs/" + run.ID.String(), Output: c.Output,
	}
	if !reflect.DeepEqual(c, want) || c.Output.Title != "Queued" {
		t.Errorf("queued check run = %+v, want %+v", c, want)
	}

	e.addFinding(t, run, store.SeverityHigh, "SQL injection in /search", `{"file":"app/search.go","line":42}`)
	e.addFinding(t, run, store.SeverityLow, "Slow page", `{"url":"http://app/"}`)
	run = e.finish(t, run, store.RunStatusFailed)
	e.report(t, run)
	c = e.onlyCheckRun(t)
	if c.Status != "completed" || c.Conclusion != "failure" || c.CompletedAt == nil || c.Output.Title != "Failed: 2 findings" ||
		len(c.Output.Annotations) != 1 || !strings.Contains(c.Output.Summary, "1 high, 1 low") {
		t.Errorf("failed check run = %+v %+v", c, c.Output)
	}
	if got := e.get(t, run).CheckRunID; got == nil || *got != c.ID {
		t.Errorf("run.check_run_id = %v, want %d", got, c.ID)
	}
}

// onlyCheckRun returns acme-gh/web's one Check Run.
func (e env) onlyCheckRun(t *testing.T) testutil.FakeCheckRun {
	t.Helper()
	checks := e.gh.CheckRuns(webRepo)
	if len(checks) != 1 {
		t.Fatalf("%d check runs, want 1", len(checks))
	}
	return checks[0]
}

func (e env) get(t *testing.T, run store.Run) store.Run {
	t.Helper()
	r, err := e.store.GetRun(t.Context(), store.GetRunParams{OrgID: run.OrgID, ID: run.ID})
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestReportComment(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	if err := e.install(t, e.user); err != nil {
		t.Fatal(err)
	}
	first := e.prRun(t, "opened")
	e.report(t, first)
	if n := len(e.gh.Comments(webRepo, 7)); n != 0 {
		t.Fatalf("%d comments before the run finished", n)
	}
	e.addFinding(t, first, store.SeverityCritical, "@octocat see [this](https://evil.example) `rm -rf`\n# heading", `{}`)
	first = e.finish(t, first, store.RunStatusFailed)
	e.report(t, first)
	e.report(t, first) // updates the same comment
	comments := e.gh.Comments(webRepo, 7)
	if len(comments) != 1 || !strings.HasPrefix(comments[0].Body, "<!-- august:run-summary -->") ||
		!strings.Contains(comments[0].Body, "`@octocat see [this](https://evil.example) 'rm -rf' # heading`") {
		t.Fatalf("comments = %+v", comments)
	}

	// Deleted by someone: the next report posts it again.
	e.gh.DeleteComment(comments[0].ID)
	e.report(t, first)
	if c := e.gh.Comments(webRepo, 7); len(c) != 1 || c[0].ID == comments[0].ID {
		t.Fatalf("after deletion comments = %+v", c)
	}

	// A newer run takes over the comment; the older run no longer touches it.
	second := e.finish(t, e.prRun(t, "synchronize"), store.RunStatusPassed)
	e.report(t, second)
	e.report(t, first)
	c := e.gh.Comments(webRepo, 7)
	if len(c) != 1 || !strings.Contains(c[0].Body, "### August: Passed") || !strings.Contains(c[0].Body, "No findings.") {
		t.Errorf("comment after the newer run = %+v", c)
	}
}

func TestReportSkips(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	if err := e.install(t, e.user); err != nil {
		t.Fatal(err)
	}
	// A push run finishes with a Check Run but no comment.
	if err := e.send(t, "push", push(1, webRepo, "refs/heads/main", sha1)); err != nil {
		t.Fatal(err)
	}
	pushRun := e.finish(t, e.runs(t)[0], store.RunStatusPassed)
	e.report(t, pushRun)
	if c := e.gh.CheckRuns(webRepo); len(c) != 1 || c[0].Conclusion != "success" {
		t.Errorf("push run check = %+v", c)
	}

	// A dry run of a proposed august.yml reports nothing.
	dry, err := e.store.CreateRun(t.Context(), testutil.DryRun(pushRun.OrgID, pushRun.RepoID, "version: 1\n"))
	if err != nil {
		t.Fatal(err)
	}
	e.report(t, dry)
	if n := len(e.gh.CheckRuns(webRepo)); n != 1 {
		t.Errorf("%d check runs after a dry run, want 1", n)
	}

	// A canceled PR run gets a cancelled check and no comment.
	pr := e.prRun(t, "opened")
	err = e.store.WithTx(t.Context(), func(tx *store.Tx) error {
		_, err := orchestrator.Cancel(t.Context(), tx, e.jobs, pr)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	e.report(t, pr)
	if c := e.gh.CheckRuns(webRepo); len(c) != 2 || c[1].Conclusion != "cancelled" {
		t.Errorf("canceled run check = %+v", c)
	}
	if n := len(e.gh.Comments(webRepo, 7)); n != 0 {
		t.Errorf("a canceled run posted %d comments", n)
	}

	// A suspended installation reports nothing.
	reopened := e.prRun(t, "reopened")
	if err := e.send(t, "installation", map[string]any{"action": "suspend", "installation": map[string]any{"id": installationID}}); err != nil {
		t.Fatal(err)
	}
	e.report(t, reopened)
	if n := len(e.gh.CheckRuns(webRepo)); n != 2 {
		t.Errorf("%d check runs after suspension, want 2", n)
	}
}

// checkEvent is a check_run or check_suite webhook on acme-gh/web.
func checkEvent(kind, action, key, value string) map[string]any {
	return map[string]any{
		"action": action, kind: map[string]any{key: value}, "installation": map[string]any{"id": installationID},
		"repository": map[string]any{"id": 1, "full_name": webRepo, "default_branch": "main"},
	}
}

// rerunEnv has one PR run and one push run on acme-gh/web.
func rerunEnv(t *testing.T) (env, store.Run) {
	t.Helper()
	e := newEnv(t)
	if err := e.install(t, e.user); err != nil {
		t.Fatal(err)
	}
	pr := e.prRun(t, "opened")
	if err := e.send(t, "push", push(1, webRepo, "refs/heads/main", sha1)); err != nil {
		t.Fatal(err)
	}
	return e, pr
}

func TestRerunIgnores(t *testing.T) {
	t.Parallel()
	e, pr := rerunEnv(t)
	event := checkEvent
	ignored := []struct {
		event   string
		payload map[string]any
	}{
		{"check_run", event("check_run", "created", "external_id", pr.ID.String())},
		{"check_run", event("check_run", "rerequested", "external_id", "not-a-uuid")},
		{"check_run", event("check_run", "rerequested", "external_id", "0190b3f4-0000-7000-8000-000000000000")},
		{"check_suite", event("check_suite", "rerequested", "head_sha", strings.Repeat("9", 40))},
		{"check_suite", event("check_suite", "completed", "head_sha", sha1)},
	}
	for _, ev := range ignored {
		if err := e.send(t, ev.event, ev.payload); err != nil {
			t.Fatal(err)
		}
	}
	if n := len(e.runs(t)); n != 2 {
		t.Fatalf("%d runs after ignored events, want 2", n)
	}
}

func TestRerunWebhooks(t *testing.T) {
	t.Parallel()
	e, pr := rerunEnv(t)
	event := checkEvent
	// The suite reruns the commit's newest run that GitHub knows, not a dry run.
	dry := testutil.DryRun(pr.OrgID, pr.RepoID, "version: 1\n")
	dry.HeadSha = sha1
	if _, err := e.store.CreateRun(t.Context(), dry); err != nil {
		t.Fatal(err)
	}
	if err := e.send(t, "check_run", event("check_run", "rerequested", "external_id", pr.ID.String())); err != nil {
		t.Fatal(err)
	}
	if err := e.send(t, "check_suite", event("check_suite", "rerequested", "head_sha", sha1)); err != nil {
		t.Fatal(err)
	}
	runs := e.runs(t)
	if len(runs) != 5 {
		t.Fatalf("%d runs, want 5", len(runs))
	}
	pushAgain, prAgain := runs[0], runs[1]
	if prAgain.Trigger != store.RunTriggerPullRequest || *prAgain.PrNumber != 7 || prAgain.HeadSha != sha2 || *prAgain.BaseSha != sha1 {
		t.Errorf("PR rerun = %+v", prAgain)
	}
	if pushAgain.Trigger != store.RunTriggerPush || pushAgain.HeadSha != sha1 || pushAgain.PrNumber != nil {
		t.Errorf("push rerun = %+v", pushAgain)
	}
	if got := e.get(t, pr).Status; got != store.RunStatusCanceled {
		t.Errorf("the rerun's original PR run is %s, want canceled (superseded)", got)
	}
}
