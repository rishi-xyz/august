package suites

import (
	"cmp"
	"errors"
	"fmt"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/august-dev/august/runner/client"
	"github.com/august-dev/august/runner/report"
	"github.com/august-dev/august/runner/result"
)

// How results become findings (test-phases.md#existing-tests):
//   - A failing test is a bug, high: a repository's own test failing is a
//     regression the push should not merge with. The control plane fails a
//     run only on new findings, so a test that already fails on the base
//     branch keeps its fingerprint and does not fail the run again.
//   - A test that failed and then passed (a retry, or reported both ways)
//     is flaky, low: worth knowing, not worth blocking a merge.
//   - Skipped and todo tests are only counted.
//   - A suite that gives no results is a blocker, high: it timed out, or
//     its report is missing or unreadable, so August cannot say whether
//     its tests pass.
//   - A suite without a report that exits non-zero is a bug, high: the
//     exit code is all it says. One with a report whose tests all passed
//     but that exits non-zero (a coverage threshold, a lint step) is a bug,
//     medium: shown, but not failing the run on its own.

// Outcome is the tests phase's results.
type Outcome struct {
	Findings []client.NewFinding
	// Event is the phase's status, with its counts as the summary.
	Event client.RunnerEvent
}

// Bounds on what the phase reports. A run carries at most 1000 findings
// (api/openapi.yaml), and other phases need room.
const (
	// MaxTestFindings is the most failing or flaky tests listed one by
	// one over all suites; the rest of each suite's become one finding.
	MaxTestFindings = 200
	maxTitleRunes   = 64  // with up to 4 bytes a rune, a title stays under 300 bytes
	maxNameRunes    = 200 // a test's name in a detail
	maxBodyRunes    = 2500
	maxOutputRunes  = 1200
	maxLogRunes     = 3000
)

var (
	// hexAddr is a memory address, which changes from run to run.
	hexAddr = regexp.MustCompile(`0x[0-9a-fA-F]{6,}`)
	// duration is a time some runners append to a test's name.
	duration = regexp.MustCompile(`\s*\([0-9]+(\.[0-9]+)?\s?(ms|s)\)$`)
)

// test is one test, its cases (one per run of it) merged.
type test struct {
	scope, name string
	c           report.Case
	passed      bool
}

// bucket is the one count a test adds to the summary.
func (t *test) bucket() string {
	switch {
	case t.c.Status.Failing() && t.passed, t.c.Flaky:
		return "flaky"
	case t.c.Status == report.StatusPassed:
		return "passed"
	}
	return string(t.c.Status)
}

// identity is what names a test across runs: its class, or its suites when
// it has none, and its name, without the noise of addresses and timings.
func identity(c report.Case) (scope, name string) {
	scope = c.Class
	if scope == "" {
		scope = strings.Join(c.Path, " > ")
	}
	norm := func(s string) string {
		s = strings.Join(strings.Fields(s), " ")
		return hexAddr.ReplaceAllString(duration.ReplaceAllString(s, ""), "0x?")
	}
	return norm(scope), norm(c.Name)
}

// display is a test's name for people: jest-junit repeats the class in
// the name, so a name that contains it stands alone.
func (t *test) display() string {
	if t.scope == "" || strings.Contains(t.name, t.scope) {
		return t.name
	}
	return t.scope + " > " + t.name
}

// merge groups a report's cases by test, in report order.
func merge(cases []report.Case) []*test {
	var tests []*test
	byID := map[[2]string]*test{}
	for _, c := range cases {
		scope, name := identity(c)
		t := byID[[2]string{scope, name}]
		if t == nil {
			t = &test{scope: scope, name: name, c: c}
			byID[[2]string{scope, name}] = t
			tests = append(tests, t)
		}
		if c.Status == report.StatusPassed {
			t.passed = true
		}
		if c.Status.Failing() && !t.c.Status.Failing() {
			t.c = c
		}
	}
	return tests
}

// outcome turns the suites' runs into the phase's findings and event.
func outcome(runs []ran) *Outcome {
	o := &Outcome{}
	counts := map[string]int{"suites": len(runs)}
	budget := MaxTestFindings
	for _, r := range runs {
		o.Findings = append(o.Findings, suiteFindings(r, counts, &budget)...)
	}
	status := client.PhaseStatusPassed
	switch {
	case len(runs) == 0:
		status = client.PhaseStatusSkipped
	case slices.ContainsFunc(o.Findings, func(f client.NewFinding) bool {
		return f.Kind == client.FindingKindBug || f.Kind == client.FindingKindBlocker
	}):
		status = client.PhaseStatusFailed
	}
	summary := make(map[string]any, len(counts))
	for k, v := range counts {
		summary[k] = v
	}
	o.Event = client.RunnerEvent{Phase: client.PhaseTests, Status: status, Summary: &summary}
	return o
}

// suiteFindings is one suite's findings; it adds its tests to counts and
// takes the findings it lists from budget.
func suiteFindings(r ran, counts map[string]int, budget *int) []client.NewFinding {
	s := r.suite
	switch {
	case r.timedOut:
		return []client.NewFinding{noResults(r, "timeout", "timed out",
			"it was still running after "+r.timeout.String()+", so it was stopped.",
			"Make the suite finish sooner, or raise `timeout` for it in august.yml.")}
	case s.Report.Path == "" && r.code != 0:
		return []client.NewFinding{exitFinding(r, client.SeverityHigh, "failed", "failed: it exited with code "+strconv.Itoa(r.code))}
	case s.Report.Path == "":
		return nil
	case r.reportErr != nil:
		return []client.NewFinding{noResults(r, "report", "gave no results", reportProblem(r), reportFix(r))}
	}
	tests := merge(r.report.Cases)
	failing := false
	for _, t := range tests {
		counts["tests"]++
		counts[t.bucket()]++
		failing = failing || t.c.Status.Failing()
	}
	out := testFindings(r, tests, budget)
	if r.code != 0 && !failing {
		out = append(out, exitFinding(r, client.SeverityMedium, "exited non-zero",
			"exited with code "+strconv.Itoa(r.code)+" though no test in its report failed"))
	}
	return out
}

// testFindings lists the suite's failing and flaky tests, sorted so the
// same ones are listed each run, up to budget; the rest become one.
func testFindings(r ran, tests []*test, budget *int) []client.NewFinding {
	var notable []*test
	for _, t := range tests {
		if b := t.bucket(); b != "passed" && b != string(report.StatusSkipped) {
			notable = append(notable, t)
		}
	}
	slices.SortFunc(notable, func(a, b *test) int { return cmp.Or(cmp.Compare(a.scope, b.scope), cmp.Compare(a.name, b.name)) })
	n := min(len(notable), *budget)
	*budget -= n
	out := make([]client.NewFinding, 0, n+1)
	for _, t := range notable[:n] {
		out = append(out, testFinding(r, t))
	}
	if rest := notable[n:]; len(rest) > 0 {
		out = append(out, moreFinding(r, rest))
	}
	return out
}

func testFinding(r ran, t *test) client.NewFinding {
	c, name := t.c, t.display()
	verb, kind, sev := "failed", client.FindingKindBug, client.SeverityHigh
	switch {
	case t.bucket() == "flaky":
		verb, kind, sev = "is flaky", client.FindingKindFlaky, client.SeverityLow
	case c.Status == report.StatusErrored:
		verb = "ended with an error"
	}
	var d strings.Builder
	fmt.Fprintf(&d, "The test %s in the %s suite %s", result.CodeSpan(name, maxNameRunes), result.CodeSpan(r.suite.Name, 100), verb)
	if kind == client.FindingKindFlaky {
		d.WriteString(": it failed, then passed when run again")
	}
	if c.Message != "" {
		d.WriteString(": " + result.CodeSpan(c.Message, maxNameRunes))
	}
	d.WriteString(".\n")
	if c.Detail != "" {
		d.WriteString("\n**Failure**\n\n" + result.CodeBlock(c.Detail, maxBodyRunes) + "\n")
	}
	if c.Output != "" {
		d.WriteString("\n**Output**\n\n" + result.CodeBlock(c.Output, maxOutputRunes) + "\n")
	}
	f := finding(r, kind, sev, "Test "+verb+": "+result.Truncate(name, maxTitleRunes), d.String(), "test", t.scope, t.name)
	f.Location = location(c, r.workdir)
	steps := append(*f.ReproSteps, "Find "+result.CodeSpan(name, 100)+" in its report, "+result.CodeSpan(r.suite.Report.Path, 60)+".")
	f.ReproSteps = &steps
	return f
}

// moreFinding stands for the tests past the budget.
func moreFinding(r ran, rest []*test) client.NewFinding {
	kind, sev := client.FindingKindFlaky, client.SeverityLow
	if slices.ContainsFunc(rest, func(t *test) bool { return t.bucket() != "flaky" }) {
		kind, sev = client.FindingKindBug, client.SeverityHigh
	}
	var d strings.Builder
	fmt.Fprintf(&d, "%d more tests in the %s suite failed or are flaky; they are not listed one by one. The first of them:\n\n",
		len(rest), result.CodeSpan(r.suite.Name, 100))
	for _, t := range rest[:min(len(rest), 20)] {
		fmt.Fprintf(&d, "- %s\n", result.CodeSpan(t.display(), 150))
	}
	title := strconv.Itoa(len(rest)) + " more failing or flaky tests in " + result.Truncate(r.suite.Name, maxTitleRunes)
	return finding(r, kind, sev, title, d.String(), "more")
}

// noResults is a blocker for a suite that gave no results.
func noResults(r ran, what, verb, why, fix string) client.NewFinding {
	d := "The test suite " + result.CodeSpan(r.suite.Name, 100) + " " + verb + ": " + why + "\n"
	if r.log != "" {
		d += "\n**Output**\n\n" + result.CodeBlock(r.log, maxLogRunes) + "\n"
	}
	f := finding(r, client.FindingKindBlocker, client.SeverityHigh, "Test suite "+verb+": "+result.Truncate(r.suite.Name, maxTitleRunes), d, what)
	f.SuggestedFix = &fix
	return f
}

// exitFinding is a suite whose exit code is the problem.
func exitFinding(r ran, sev client.Severity, verb, why string) client.NewFinding {
	d := "The test suite " + result.CodeSpan(r.suite.Name, 100) + " " + why + ".\n"
	if r.log != "" {
		d += "\n**Output**\n\n" + result.CodeBlock(r.log, maxLogRunes) + "\n"
	}
	f := finding(r, client.FindingKindBug, sev, "Test suite "+verb+": "+result.Truncate(r.suite.Name, maxTitleRunes), d, "exit")
	if sev != client.SeverityHigh {
		f.Confidence = 0.5 // the cause is unknown, and may be intended
	}
	return f
}

// finding fills in what every finding of the phase shares; id names what
// it is about within the suite, for its fingerprint.
func finding(r ran, kind client.FindingKind, sev client.Severity, title, detail string, id ...string) client.NewFinding {
	steps := []string{"Run " + result.CodeSpan(r.suite.Run, 200) + " in the app image, with the app's environment and services."}
	return client.NewFinding{
		Phase: client.PhaseTests, Kind: kind, Severity: sev, Title: strings.Join(strings.Fields(title), " "),
		Detail: &detail, Fingerprint: result.Fingerprint(append([]string{"tests", r.suite.Name}, id...)...),
		ReproSteps: &steps, Confidence: 1,
	}
}

// location is where the test is, when the report says and it is inside
// the repository: an absolute path must be under the working directory.
func location(c report.Case, workdir string) *client.FindingLocation {
	file := strings.TrimPrefix(c.File, "file://")
	if path.IsAbs(file) {
		rel, ok := strings.CutPrefix(path.Clean(file), strings.TrimSuffix(workdir, "/")+"/")
		if !ok {
			return nil
		}
		file = rel
	}
	if file = path.Clean(file); file == "." || strings.Contains(file, "\\") || !filepath.IsLocal(filepath.FromSlash(file)) {
		return nil
	}
	loc := &client.FindingLocation{File: &file}
	if c.Line > 0 {
		loc.Line = &c.Line
	}
	return loc
}

func reportProblem(r ran) string {
	p := result.CodeSpan(r.suite.Report.Path, 200)
	switch {
	case errors.Is(r.reportErr, errNoReport):
		return "it exited with code " + strconv.Itoa(r.code) + " and wrote no report at " + p + "."
	case errors.Is(r.reportErr, report.ErrTooLarge):
		return "its report " + p + " is too large: " + result.CodeSpan(r.reportErr.Error(), 300) + "."
	}
	return "its report " + p + " could not be read as " + r.suite.Report.Format + ": " + result.CodeSpan(r.reportErr.Error(), 300) + "."
}

func reportFix(r ran) string {
	if errors.Is(r.reportErr, errNoReport) {
		return "The command runs through `sh -c` in the app image's working directory (" + result.CodeSpan(r.workdir, 200) +
			"), and `report.path` is relative to it. Check that the command writes its report there, even when tests fail; " +
			"the output above shows how it ended."
	}
	return "Check that the test runner writes " + r.suite.Report.Format + " to `report.path`, and nothing else to that file. " +
		"Reports may be at most " + strconv.Itoa(report.MaxBytes>>20) + " MiB with " + strconv.Itoa(report.MaxCases) + " test cases, and XML may not declare a DOCTYPE."
}
