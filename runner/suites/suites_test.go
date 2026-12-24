package suites

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/august-dev/august/runner/boot"
	"github.com/august-dev/august/runner/config"
	"github.com/august-dev/august/runner/report"
	"github.com/august-dev/august/runner/sandbox"
	"github.com/august-dev/august/runner/sandbox/docker/dockertest"
	"github.com/august-dev/august/runner/testbox"
)

// repo is an app whose image holds its test scripts and a stale report.
var repo = map[string]string{
	"Dockerfile": "FROM busybox:1.37.0\nWORKDIR /repo\nCOPY . .\nRUN mkdir /www && echo ok > /www/health\n" +
		"CMD [\"sh\", \"-c\", \"httpd -f -p $PORT -h /www\"]\n",
	// unit.sh fails one test, and another when the environment is wrong.
	"unit.sh": `mkdir -p reports
env=""
[ "$AUGUST_APP_URL" = http://app.test:8080 ] && [ "$CI" = true ] && [ "$GREETING" = hi ] && wget -q -O- "$AUGUST_APP_URL/health" || env='<failure message="environment"/>'
cat > reports/unit.xml <<EOF
<testsuite name="unit"><testcase classname="cart" name="adds"/><testcase classname="cart" name="env">$env</testcase>
<testcase classname="cart" name="removes"><failure message="want 0">cart_test.go:42</failure></testcase></testsuite>
EOF
echo ran the unit tests
exit 1
`,
	"reports/stale.xml": `<testsuite name="old"><testcase name="passed last time"/></testsuite>`,
}

// TestRun boots an app and runs a suite for each way one can end. It
// checks a suite runs in the image's working directory with the app's
// environment, can reach the app, and that a report baked into the image
// is not taken for the run's.
func TestRun(t *testing.T) {
	t.Parallel()
	sb := testbox.New(t, sandbox.Spec{})
	c := config.Config{Version: config.Version, App: config.App{
		Build: config.Build{Dockerfile: "Dockerfile"}, Port: 8080, Env: map[string]string{"GREETING": "hi"},
		Health: config.Health{Path: "/health", Timeout: config.Duration(time.Minute)},
	}}
	app, err := boot.Boot(t.Context(), sb, boot.Request{Root: testbox.Checkout(t, repo), Config: c, ToolImage: dockertest.RunnerImage(t)})
	if be := (*boot.Error)(nil); errors.As(err, &be) {
		t.Fatalf("%v: %s\n%s", err, be.Blocker.Detail, be.Blocker.Logs)
	} else if err != nil {
		t.Fatal(err)
	}
	suites := []config.Suite{
		{Name: "unit", Run: "sh unit.sh", Report: config.Report{Format: report.FormatJUnit, Path: "reports/unit.xml"}},
		{Name: "tap", Run: `printf 'TAP version 14\n1..2\nok 1 - a\nnot ok 2 - b\n' > out.tap`, Report: config.Report{Format: report.FormatTAP, Path: "out.tap"}},
		{Name: "stale", Run: "true", Report: config.Report{Format: report.FormatJUnit, Path: "reports/stale.xml"}},
		{Name: "lint", Run: "echo lint failed; exit 3"},
		{Name: "slow", Run: "sleep 60", Timeout: config.Duration(2 * time.Second)},
	}
	o, err := Run(t.Context(), sb, Request{Image: app.Image, Env: app.Env, AppURL: app.URL, Suites: suites})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"bug high Test failed: cart > removes",
		"bug high Test failed: b",
		"blocker high Test suite gave no results: stale",
		"bug high Test suite failed: lint",
		"blocker high Test suite timed out: slow",
	}
	if got := briefs(o); strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("findings:\n%s\nwant:\n%s\nfirst detail:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"), *o.Findings[0].Detail)
	}
	if s := *o.Event.Summary; s["tests"] != 5 || s["passed"] != 3 || s["failed"] != 2 {
		t.Errorf("summary %v", s)
	}
	if fix := *o.Findings[2].SuggestedFix; !strings.Contains(fix, "(`/repo`)") {
		t.Errorf("stale report fix: %s", fix)
	}
	if d := *o.Findings[3].Detail; !strings.Contains(d, "exited with code 3") || !strings.Contains(d, "lint failed") {
		t.Errorf("lint detail: %s", d)
	}
}
