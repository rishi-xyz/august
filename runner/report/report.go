// Package report parses the test reports a repository's own suites write,
// JUnit XML and TAP, into one list of test cases (test-phases.md, phase 2).
// Reports come from customer code, so they are untrusted: reading stops at
// MaxBytes, kept text is capped per field and in total, nesting is bounded,
// and XML may not declare a DOCTYPE (no entities, external or internal).
package report

import (
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"unicode/utf8"
)

// Report formats, as `august.yml` names them (tests[].report.format).
const (
	FormatJUnit = "junit"
	FormatTAP   = "tap"
)

// Formats lists every format Parse reads.
var Formats = []string{FormatJUnit, FormatTAP}

// Bounds on one report.
const (
	// MaxBytes is the largest report read.
	MaxBytes = 64 << 20
	// MaxCases is the most test cases one report may hold.
	MaxCases = 100_000
	// MaxDepth bounds nesting: XML elements, or TAP subtest levels.
	MaxDepth = 64
	// MaxText is how much of one text field (a failure's body, a test's
	// output) is kept; the rest is cut.
	MaxText = 16 << 10
	// maxTotalText is the text kept over all cases; past it, text is
	// dropped, so a report full of huge failures stays bounded in memory.
	maxTotalText = 8 << 20
)

// Errors. Parse wraps one of them with the reason.
var (
	// ErrTooLarge is a report over MaxBytes, MaxCases or MaxDepth.
	ErrTooLarge = errors.New("the report is too large")
	// ErrInvalid is a report that is not in the format it should be.
	ErrInvalid = errors.New("the report is not valid")
)

// Status is how a test case ended.
type Status string

// Statuses.
const (
	// StatusPassed is a test that passed.
	StatusPassed Status = "passed"
	// StatusFailed is a failed assertion (JUnit <failure>, TAP "not ok").
	StatusFailed Status = "failed"
	// StatusErrored is an error outside the assertions, such as an
	// exception in setup (JUnit <error>, TAP "Bail out!").
	StatusErrored Status = "errored"
	// StatusSkipped is a test that did not run, or a TAP todo.
	StatusSkipped Status = "skipped"
)

// Failing reports whether s fails the suite.
func (s Status) Failing() bool { return s == StatusFailed || s == StatusErrored }

// Case is one test case.
type Case struct {
	// Path names the suites around the case, outermost first: JUnit
	// <testsuite> names, or TAP parent tests.
	Path []string
	// Class is the JUnit classname; empty in TAP.
	Class string
	Name  string
	// File and Line are where the test is, as the report says (it may be
	// absolute); zero when it does not.
	File   string
	Line   int
	Status Status
	// Flaky is a test that failed and then passed on a retry.
	Flaky bool
	// Message is the one-line reason it failed or was skipped.
	Message string
	// Detail is the failure's body: a stack trace, TAP YAML diagnostics.
	Detail string
	// Output is what the test printed (JUnit system-out and system-err).
	Output string
}

// Report is a parsed report.
type Report struct {
	Cases []Case
}

// Parse reads a report in format, one of Formats.
func Parse(format string, r io.Reader) (*Report, error) {
	lr := &limitReader{r: r, n: MaxBytes}
	switch format {
	case FormatJUnit:
		return parseJUnit(lr)
	case FormatTAP:
		return parseTAP(lr)
	}
	return nil, fmt.Errorf("%w: unknown format %q (%s)", ErrInvalid, format, strings.Join(Formats, ", "))
}

// limitReader fails with ErrTooLarge past n bytes, where io.LimitReader
// would end quietly and leave a cut report looking complete.
type limitReader struct {
	r io.Reader
	n int64
}

func (l *limitReader) Read(p []byte) (int, error) {
	if l.n < 0 {
		return 0, fmt.Errorf("%w: over %d MiB", ErrTooLarge, MaxBytes>>20)
	}
	p = p[:min(int64(len(p)), l.n+1)]
	n, err := l.r.Read(p)
	l.n -= int64(n)
	if l.n < 0 {
		return 0, fmt.Errorf("%w: over %d MiB", ErrTooLarge, MaxBytes>>20)
	}
	return n, err
}

// builder collects a report's cases within the bounds.
type builder struct {
	cases []Case
	// text is what is left of maxTotalText.
	text int
}

func newBuilder() *builder { return &builder{text: maxTotalText} }

// add keeps c; a passing case's text is dropped, as nothing shows it.
func (b *builder) add(c Case) error {
	if len(b.cases) >= MaxCases {
		return fmt.Errorf("%w: over %d test cases", ErrTooLarge, MaxCases)
	}
	if !c.Status.Failing() {
		c.Detail, c.Output = "", ""
	}
	c.Name, c.Class, c.Message = oneLine(c.Name), oneLine(c.Class), oneLine(c.Message)
	for _, s := range []*string{&c.Detail, &c.Output} {
		*s = b.keep(*s)
	}
	c.Path = slices.Clone(c.Path)
	b.cases = append(b.cases, c)
	return nil
}

// keep cuts s to MaxText and to what is left of the total.
func (b *builder) keep(s string) string {
	s = cut(s, min(MaxText, b.text))
	b.text -= len(s)
	return s
}

func (b *builder) report() *Report { return &Report{Cases: b.cases} }

// textBuf collects an element's text up to MaxText.
type textBuf struct{ strings.Builder }

func (t *textBuf) add(s string) {
	if room := MaxText - t.Len(); room > 0 {
		_, _ = t.WriteString(cut(s, room))
	}
}

// cut shortens s to at most n bytes, on a rune boundary.
func cut(s string, n int) string {
	if len(s) <= n {
		return s
	}
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:max(n, 0)]
}

// oneLine collapses whitespace, so a name or message fits on one line.
func oneLine(s string) string { return cut(strings.Join(strings.Fields(s), " "), MaxText) }
