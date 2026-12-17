package report

import (
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
)

// JUnit XML has no single standard. The parser reads what the common
// writers produce: jest-junit, pytest, go-junit-report, Maven Surefire and
// others. <testsuites> is optional and <testsuite>s nest. A <testcase>
// holds <failure>, <error> or <skipped>, and Surefire's reruns:
// <flakyFailure>/<flakyError> on a test that passed on a retry, and
// <rerunFailure>/<rerunError> on one that never passed. Counts in
// attributes are ignored, since the cases are what is reported, except for
// a suite that claims failures but lists no case (a suite that crashed).

// junit is the parser's state while it streams the XML.
type junit struct {
	b *builder
	// suites are the open <testsuite>s, outermost first.
	suites []*junitSuite
	// tc is the open <testcase>; nil outside one.
	tc *junitCase
	// text receives character data; nil when nothing is collecting.
	text *textBuf
	// textEnd is the depth whose end element stops collecting.
	textEnd int
	depth   int
	// started is set at the root element.
	started bool
}

type junitSuite struct {
	name, file string
	// claimed is the failures plus errors its attributes declare.
	claimed  int
	children int
	out      textBuf
	// failure is a <failure> or <error> directly in the suite.
	failure *junitCase
}

type junitCase struct {
	c Case
	// depth is where its element is, so a nested <testcase> cannot close it.
	depth int
	flaky bool
	body  textBuf
	out   textBuf
}

func parseJUnit(r io.Reader) (*Report, error) {
	d := xml.NewDecoder(r)
	d.Strict = true
	p := &junit{b: newBuilder()}
	for {
		tok, err := d.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			if errors.Is(err, ErrTooLarge) {
				return nil, err
			}
			return nil, fmt.Errorf("%w: %w", ErrInvalid, err)
		}
		switch t := tok.(type) {
		case xml.Directive:
			// Entities are how XXE and "billion laughs" attacks work. Go's
			// decoder expands neither, but no report needs a DOCTYPE.
			return nil, fmt.Errorf("%w: a DOCTYPE or other directive is not allowed", ErrInvalid)
		case xml.StartElement:
			err = p.start(t)
		case xml.EndElement:
			err = p.end(t.Name.Local)
		case xml.CharData:
			if p.text != nil {
				p.text.add(string(t))
			}
		}
		if err != nil {
			return nil, err
		}
	}
	if !p.started {
		return nil, fmt.Errorf("%w: no XML elements", ErrInvalid)
	}
	return p.b.report(), nil
}

func (p *junit) start(t xml.StartElement) error {
	if !p.started && t.Name.Local != "testsuites" && t.Name.Local != "testsuite" {
		return fmt.Errorf("%w: the root element is <%s>, not <testsuites> or <testsuite>", ErrInvalid, t.Name.Local)
	}
	p.started = true
	p.depth++
	if p.depth > MaxDepth {
		return fmt.Errorf("%w: elements nest deeper than %d", ErrTooLarge, MaxDepth)
	}
	if p.text != nil {
		return nil // markup inside a failure or output is part of its text
	}
	a := attrs(t.Attr)
	switch t.Name.Local {
	case "testsuite":
		if len(p.suites) > 0 {
			p.suites[len(p.suites)-1].children++
		}
		p.suites = append(p.suites, &junitSuite{name: a["name"], file: a["file"], claimed: atoi(a["failures"]) + atoi(a["errors"])})
	case "testcase":
		if p.tc == nil {
			p.tc = p.newCase(a)
		}
	case "failure", "error", "skipped", "flakyFailure", "flakyError":
		p.outcome(t.Name.Local, a)
	case "system-out", "system-err":
		p.output()
	}
	return nil
}

// newCase opens a test case.
func (p *junit) newCase(a map[string]string) *junitCase {
	tc := &junitCase{depth: p.depth, c: Case{
		Class: a["classname"], Name: a["name"], File: a["file"], Line: atoi(a["line"]), Status: StatusPassed,
	}}
	for _, s := range p.suites {
		tc.c.Path = append(tc.c.Path, s.name)
		if tc.c.File == "" {
			tc.c.File = s.file
		}
	}
	if len(p.suites) > 0 {
		p.suites[len(p.suites)-1].children++
	}
	return tc
}

// outcome records a <failure>, <error>, <skipped> or a Surefire flaky run
// in the open case, or a failure directly in a suite.
func (p *junit) outcome(name string, a map[string]string) {
	tc := p.tc
	if tc == nil {
		s := p.suite()
		if s == nil || (name != "failure" && name != "error") {
			return
		}
		if s.failure == nil {
			s.failure = &junitCase{c: Case{Name: "(suite)", Status: StatusPassed}} // the element sets it
		}
		tc = s.failure
	}
	switch {
	case name == "flakyFailure" || name == "flakyError":
		tc.flaky = true
		return
	case name == "skipped":
		if !tc.c.Status.Failing() {
			tc.c.Status, tc.c.Message = StatusSkipped, a["message"]
		}
		return
	case !tc.c.Status.Failing():
		tc.c.Status = StatusFailed
		if name == "error" {
			tc.c.Status = StatusErrored
		}
		tc.c.Message = a["message"]
		if tc.c.Message == "" {
			tc.c.Message = a["type"]
		}
	}
	p.collect(&tc.body)
}

// output collects <system-out> or <system-err> into the open case, else
// the open suite.
func (p *junit) output() {
	switch {
	case p.tc != nil:
		p.collect(&p.tc.out)
	case p.suite() != nil:
		p.collect(&p.suite().out)
	}
}

func (p *junit) collect(t *textBuf) {
	if t.Len() > 0 {
		t.add("\n")
	}
	p.text, p.textEnd = t, p.depth
}

func (p *junit) suite() *junitSuite {
	if len(p.suites) == 0 {
		return nil
	}
	return p.suites[len(p.suites)-1]
}

func (p *junit) end(name string) error {
	defer func() { p.depth-- }()
	if p.text != nil {
		if p.depth == p.textEnd {
			p.text = nil
		}
		return nil
	}
	switch name {
	case "testcase":
		if tc := p.tc; tc != nil && tc.depth == p.depth {
			p.tc = nil
			return p.add(tc)
		}
	case "testsuite":
		if s := p.suite(); s != nil {
			p.suites = p.suites[:len(p.suites)-1]
			return p.endSuite(s)
		}
	}
	return nil
}

// endSuite reports a suite that failed outside its cases: a failure
// directly in it, or failures claimed with no case to show them.
func (p *junit) endSuite(s *junitSuite) error {
	f := s.failure
	if f == nil && s.children == 0 && s.claimed > 0 {
		f = &junitCase{c: Case{
			Name: "(suite)", Status: StatusErrored,
			Message: "the suite reported " + strconv.Itoa(s.claimed) + " failures or errors but no test cases",
		}}
	}
	if f == nil {
		return nil
	}
	f.out.add(s.out.String())
	for _, o := range p.suites {
		f.c.Path = append(f.c.Path, o.name)
	}
	f.c.Path, f.c.File = append(f.c.Path, s.name), s.file
	return p.add(f)
}

func (p *junit) add(tc *junitCase) error {
	tc.c.Flaky = tc.flaky && tc.c.Status == StatusPassed
	tc.c.Detail, tc.c.Output = strings.TrimSpace(tc.body.String()), strings.TrimSpace(tc.out.String())
	return p.b.add(tc.c)
}

func attrs(list []xml.Attr) map[string]string {
	m := make(map[string]string, len(list))
	for _, a := range list {
		m[a.Name.Local] = a.Value
	}
	return m
}

// atoi reads a count or line attribute; anything else is zero.
func atoi(s string) int {
	n, err := strconv.Atoi(strings.TrimSpace(s))
	if err != nil || n < 0 {
		return 0
	}
	return n
}
