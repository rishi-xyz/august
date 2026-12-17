package suites

import (
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/august-dev/august/runner/client"
	"github.com/august-dev/august/runner/config"
	"github.com/august-dev/august/runner/report"
)

// junitSuite is a suite with a JUnit report at reports/unit.xml.
func junitSuite(name string) config.Suite {
	return config.Suite{Name: name, Run: "pytest", Report: config.Report{Format: report.FormatJUnit, Path: "reports/unit.xml"}}
}

// fixture parses one of runner/report's fixtures.
func fixture(t *testing.T, format, name string) *report.Report {
	t.Helper()
	f, err := os.Open("../report/testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	r, err := report.Parse(format, f)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// brief is a finding as kind, severity and title.
func brief(f client.NewFinding) string { return fmt.Sprintf("%s %s %s", f.Kind, f.Severity, f.Title) }

func briefs(o *Outcome) []string {
	var out []string
	for _, f := range o.Findings {
		out = append(out, brief(f))
	}
	return out
}

// TestOutcome maps each way a suite can end to its findings, counts and
// phase status. The expected values are written out, not derived.
func TestOutcome(t *testing.T) {
	t.Parallel()
	pytest := fixture(t, report.FormatJUnit, "pytest.xml")
	surefire := fixture(t, report.FormatJUnit, "surefire.xml")
	passing := &report.Report{Cases: []report.Case{{Name: "ok", Status: report.StatusPassed}}}
	noReport := config.Suite{Name: "lint", Run: "make lint"}
	for _, tt := range []struct {
		name   string
		runs   []ran
		want   []string
		status client.PhaseStatus
		counts map[string]any
	}{
		{"no suites", nil, nil, client.PhaseStatusSkipped, map[string]any{"suites": 0}},
		{"failures and errors", []ran{{suite: junitSuite("unit"), code: 1, report: pytest, workdir: "/app"}}, []string{
			"bug high Test failed: tests.test_orders > test_discount[10-percent]",
			"bug high Test ended with an error: tests.test_orders > test_refund",
		}, client.PhaseStatusFailed, map[string]any{"suites": 1, "tests": 5, "passed": 1, "failed": 1, "errored": 1, "skipped": 2}},
		{"surefire reruns", []ran{{suite: junitSuite("java"), code: 1, report: surefire}}, []string{
			"bug high Test failed: com.example.shop.OrderServiceTest > cancelsAnOrder",
			"bug high Test ended with an error: com.example.shop.OrderServiceTest > refunds",
			"flaky low Test is flaky: com.example.shop.OrderServiceTest > retriesPayment",
		}, client.PhaseStatusFailed, map[string]any{"suites": 1, "tests": 4, "passed": 1, "failed": 1, "errored": 1, "flaky": 1}},
		{
			"all pass",
			[]ran{{suite: junitSuite("unit"), report: passing}},
			nil,
			client.PhaseStatusPassed,
			map[string]any{"suites": 1, "tests": 1, "passed": 1},
		},
		{"all pass, exit 2", []ran{{suite: junitSuite("unit"), code: 2, report: passing}}, []string{
			"bug medium Test suite exited non-zero: unit",
		}, client.PhaseStatusFailed, map[string]any{"suites": 1, "tests": 1, "passed": 1}},
		{"no report, exit 0", []ran{{suite: noReport}}, nil, client.PhaseStatusPassed, map[string]any{"suites": 1}},
		{"no report, exit 3", []ran{{suite: noReport, code: 3}}, []string{
			"bug high Test suite failed: lint",
		}, client.PhaseStatusFailed, map[string]any{"suites": 1}},
		{"report missing", []ran{{suite: junitSuite("unit"), code: 1, reportErr: errNoReport}}, []string{
			"blocker high Test suite gave no results: unit",
		}, client.PhaseStatusFailed, map[string]any{"suites": 1}},
		{"timed out", []ran{{suite: junitSuite("unit"), timedOut: true}}, []string{
			"blocker high Test suite timed out: unit",
		}, client.PhaseStatusFailed, map[string]any{"suites": 1}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			o := outcome(tt.runs)
			if got := briefs(o); strings.Join(got, "\n") != strings.Join(tt.want, "\n") {
				t.Errorf("findings:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(tt.want, "\n"))
			}
			if o.Event.Phase != client.PhaseTests || o.Event.Status != tt.status {
				t.Errorf("event = %s %s, want %s", o.Event.Phase, o.Event.Status, tt.status)
			}
			if got := fmt.Sprint(*o.Event.Summary); got != fmt.Sprint(tt.counts) {
				t.Errorf("summary = %s, want %s", got, fmt.Sprint(tt.counts))
			}
		})
	}
}

// TestFailingTestDetail checks a failing test's location, detail and
// repro steps.
func TestFailingTestDetail(t *testing.T) {
	t.Parallel()
	jest := fixture(t, report.FormatJUnit, "jest.xml")
	jest.Cases[1].File = "/app/src/login.test.ts"
	o := outcome([]ran{{suite: junitSuite("web"), code: 1, report: jest, workdir: "/app"}})
	if len(o.Findings) != 1 {
		t.Fatalf("findings: %v", briefs(o))
	}
	f := o.Findings[0]
	if f.Title != "Test failed: Login form shows an error for a wrong password" {
		t.Errorf("title %q", f.Title)
	}
	if f.Location == nil || *f.Location.File != "src/login.test.ts" || f.Location.Line != nil {
		t.Errorf("location %+v", f.Location)
	}
	for _, want := range []string{"in the `web` suite failed.", "**Failure**\n\n```text\nError: expect(received).toBe(expected)", `Received: undefined`} {
		if !strings.Contains(*f.Detail, want) {
			t.Errorf("detail lacks %q:\n%s", want, *f.Detail)
		}
	}
	if s := *f.ReproSteps; len(s) != 2 || s[0] != "Run `pytest` in the app image, with the app's environment and services." {
		t.Errorf("repro steps %q", s)
	}
}

// TestFingerprint checks a test keeps its fingerprint when only noise
// changes, and gets another when the suite or the test does.
func TestFingerprint(t *testing.T) {
	t.Parallel()
	fp := func(suite string, c report.Case) string {
		c.Status = report.StatusFailed
		o := outcome([]ran{{suite: junitSuite(suite), report: &report.Report{Cases: []report.Case{c}}}})
		return o.Findings[0].Fingerprint
	}
	base := report.Case{Class: "tests.test_orders", Name: "test_discount[10-percent]", Message: "assert 90 == 80"}
	// printf 'tests\0unit\0test\0tests.test_orders\0test_discount[10-percent]' | sha256sum | cut -c1-32
	if got := fp("unit", base); got != "0b5b0420a588ec2a50047b397399fd91" {
		t.Errorf("pinned fingerprint = %s", got)
	}
	same := []report.Case{
		{Class: "tests.test_orders", Name: "test_discount[10-percent]", Message: "assert 91 == 80", Detail: "other trace", Line: 99},
		{Class: "tests.test_orders", Name: "test_discount[10-percent] (12ms)"},
		{Class: "tests.test_orders", Name: "test_discount[10-percent]  ", Path: []string{"other run"}},
	}
	for _, c := range same {
		if fp("unit", c) != fp("unit", base) {
			t.Errorf("%+v changed the fingerprint", c)
		}
	}
	if fp("unit", report.Case{Name: "uses <Obj at 0x7f3a2b1c9d10>"}) != fp("unit", report.Case{Name: "uses <Obj at 0x7f00deadbeef>"}) {
		t.Error("a memory address changed the fingerprint")
	}
	differ := []string{
		fp("integration", base),
		fp("unit", report.Case{Class: "tests.test_orders", Name: "test_discount[20-percent]"}),
		fp("unit", report.Case{Class: "tests.test_refunds", Name: "test_discount[10-percent]"}),
		fp("unit", report.Case{Path: []string{"tests.test_orders"}, Name: "other"}),
	}
	for i, d := range differ {
		if d == fp("unit", base) {
			t.Errorf("case %d kept the fingerprint", i)
		}
	}
}

// TestMergeReruns checks a test reported twice, failing then passing, is
// flaky, and failing twice is one failure.
func TestMergeReruns(t *testing.T) {
	t.Parallel()
	rerun := &report.Report{Cases: []report.Case{
		{Class: "a", Name: "retried", Status: report.StatusFailed},
		{Class: "a", Name: "retried", Status: report.StatusPassed},
		{Class: "a", Name: "broken", Status: report.StatusFailed},
		{Class: "a", Name: "broken", Status: report.StatusFailed},
	}}
	o := outcome([]ran{{suite: junitSuite("unit"), code: 1, report: rerun}})
	want := "bug high Test failed: a > broken\nflaky low Test is flaky: a > retried"
	if got := strings.Join(briefs(o), "\n"); got != want {
		t.Errorf("findings:\n%s\nwant:\n%s", got, want)
	}
}

// TestBudget checks that past MaxTestFindings, the same tests are listed
// each run and the rest become one finding per suite.
func TestBudget(t *testing.T) {
	t.Parallel()
	var cases []report.Case
	for i := range MaxTestFindings + 50 {
		cases = append(cases, report.Case{Class: "c", Name: fmt.Sprintf("t%03d", MaxTestFindings+49-i), Status: report.StatusFailed})
	}
	o := outcome([]ran{
		{suite: junitSuite("unit"), code: 1, report: &report.Report{Cases: cases}},
		{suite: junitSuite("e2e"), code: 1, report: &report.Report{Cases: cases[:3]}},
	})
	got := briefs(o)
	if len(got) != MaxTestFindings+2 || got[0] != "bug high Test failed: c > t000" || got[MaxTestFindings-1] != "bug high Test failed: c > t199" {
		t.Fatalf("%d findings, first %q", len(got), got[0])
	}
	for i, want := range []string{"bug high 50 more failing or flaky tests in unit", "bug high 3 more failing or flaky tests in e2e"} {
		if got[MaxTestFindings+i] != want {
			t.Errorf("finding %d = %q, want %q", MaxTestFindings+i, got[MaxTestFindings+i], want)
		}
	}
}

// TestFindingsFitTheAPI builds the largest findings the phase can make,
// with four-byte runes everywhere, and checks the API's limits in bytes.
func TestFindingsFitTheAPI(t *testing.T) {
	t.Parallel()
	huge := strings.Repeat("𝄞", report.MaxText)
	s := config.Suite{Name: huge, Run: huge, Report: config.Report{Format: report.FormatJUnit, Path: huge}}
	var cases []report.Case
	for i := range 30 {
		cases = append(cases, report.Case{Class: huge, Name: fmt.Sprint(i, huge), Status: report.StatusFailed, Message: huge, Detail: huge, Output: huge})
	}
	o := outcome([]ran{
		{suite: s, code: 1, report: &report.Report{Cases: cases}, workdir: huge},
		{suite: s, timedOut: true, log: huge},
		{suite: s, reportErr: fmt.Errorf("%w: %s", report.ErrInvalid, huge), log: huge, workdir: huge},
		{suite: s, reportErr: errNoReport, log: huge, workdir: huge},
		{suite: config.Suite{Name: huge, Run: huge}, code: 1, log: huge},
	})
	o.Findings = append(o.Findings, moreFinding(ran{suite: s}, merge(cases)))
	for _, f := range o.Findings {
		fix := ""
		if f.SuggestedFix != nil {
			fix = *f.SuggestedFix
		}
		if len(f.Title) > 300 || len(*f.Detail) > 20000 || len(fix) > 20000 || len(f.Fingerprint) > 200 {
			t.Errorf("%s: title %d, detail %d, fix %d bytes", f.Kind, len(f.Title), len(*f.Detail), len(fix))
		}
		for _, step := range *f.ReproSteps {
			if len(step) > 1000 {
				t.Errorf("a repro step of %d bytes", len(step))
			}
		}
	}
}

// TestLocation keeps only paths inside the repository.
func TestLocation(t *testing.T) {
	t.Parallel()
	for file, want := range map[string]string{
		"tests/test_x.py":                "tests/test_x.py",
		"./src/../src/a.ts":              "src/a.ts",
		"/app/src/a.test.ts":             "src/a.test.ts",
		"file:///app/src/a.test.ts":      "src/a.test.ts",
		"/application/src/a.ts":          "",
		"/etc/passwd":                    "",
		"../outside.ts":                  "",
		"":                               "",
		"/app":                           "",
		"/app/../etc/passwd":             "",
		"C:\\repo\\a.ts":                 "",
		"src/" + strings.Repeat("a/", 3): "src/a/a/a",
	} {
		got := ""
		if loc := location(report.Case{File: file, Line: 3}, "/app"); loc != nil {
			got = *loc.File
		}
		if got != want {
			t.Errorf("location(%q) = %q, want %q", file, got, want)
		}
	}
}
