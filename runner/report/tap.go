package report

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strconv"
	"strings"
)

// TAP 13 and 14 (testanything.org): test points "ok"/"not ok" with an
// optional number, description and skip or todo directive (any case); a plan
// "1..N"; "Bail out!"; YAML diagnostics between "  ---" and "  ..."
// indented two spaces past their test point; and subtests indented four
// spaces each, ended by their parent's test point (Node's test runner,
// node-tap and TAP 14 write them this way). Anything else is ignored, as
// the spec says.
//
// Leaves are reported: a parent stands for its subtests, and is reported
// itself only when it fails with no failing subtest (a subtest plan not
// met, say). A failing todo is not a failure; it counts as skipped.

var (
	tapPoint = regexp.MustCompile(`^(not )?ok\b\s*([0-9]+)?\s*(?:-\s*)?(.*)$`)
	tapPlan  = regexp.MustCompile(`^1\.\.([0-9]+)`)
	// tapLocation is a YAML location: file:line[:column].
	tapLocation = regexp.MustCompile(`^(.+?):([0-9]+)(?::[0-9]+)?$`)
)

// tap is the parser's state.
type tap struct {
	b *builder
	// levels are the open subtest levels by depth; levels[0] is the top.
	levels []*tapLevel
	// last is the index of the last test point's case at each depth, for
	// its YAML block; -1 when it was not kept.
	last  int
	depth int
	// yaml is the open YAML block, indented yamlIndent spaces.
	yaml       *textBuf
	yamlIndent int
	bailed     bool
	seen       bool
}

// tapLevel is one depth of test points.
type tapLevel struct {
	// start is the first case of the level in b.cases.
	start           int
	planned, points int
	hasPlan         bool
}

func parseTAP(r io.Reader) (*Report, error) {
	p := &tap{b: newBuilder(), levels: []*tapLevel{{}}, last: -1}
	br := bufio.NewReader(r)
	for !p.bailed {
		line, err := readLine(br)
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, err
		}
		if err := p.line(line); err != nil {
			return nil, err
		}
	}
	p.endYAML()
	if !p.seen {
		return nil, fmt.Errorf("%w: no TAP plan or test lines", ErrInvalid)
	}
	if err := p.close(0); err != nil {
		return nil, err
	}
	if err := p.checkPlan(p.levels[0]); err != nil {
		return nil, err
	}
	return p.b.report(), nil
}

// readLine reads one line, keeping at most MaxText bytes of it.
func readLine(r *bufio.Reader) (string, error) {
	var b []byte
	for {
		chunk, more, err := r.ReadLine()
		if err != nil {
			return "", err
		}
		b = append(b, chunk[:min(len(chunk), MaxText-len(b))]...)
		if !more {
			return string(b), nil
		}
	}
}

func (p *tap) line(raw string) error {
	text := strings.TrimLeft(raw, " ")
	indent := len(raw) - len(text)
	if p.yaml != nil {
		if indent >= p.yamlIndent || strings.TrimSpace(raw) == "" {
			if strings.TrimSpace(raw) == "..." {
				p.endYAML()
			} else {
				p.yaml.add(raw[min(p.yamlIndent, len(raw)):] + "\n")
			}
			return nil
		}
		p.endYAML() // a block left open ends at the next line outside it
	}
	depth := indent / 4
	if depth > MaxDepth {
		return fmt.Errorf("%w: subtests nest deeper than %d", ErrTooLarge, MaxDepth)
	}
	switch {
	case text == "---" && indent == p.depth*4+2 && p.last >= 0:
		p.yaml, p.yamlIndent = &textBuf{}, indent
	case tapPoint.MatchString(text):
		p.last = -1
		return p.point(depth, tapPoint.FindStringSubmatch(text))
	case tapPlan.MatchString(text):
		l := p.level(depth)
		l.hasPlan, l.planned = true, atoi(tapPlan.FindStringSubmatch(text)[1])
		p.seen = true
	case strings.HasPrefix(text, "Bail out!"):
		p.bailed, p.seen = true, true
		return p.b.add(Case{Name: "Bail out!", Status: StatusErrored, Message: strings.TrimSpace(strings.TrimPrefix(text, "Bail out!"))})
	}
	if text != "" && text != "---" {
		p.last = -1
	}
	return nil
}

// level returns depth's level, opening it (and any above) if needed.
func (p *tap) level(depth int) *tapLevel {
	for len(p.levels) <= depth {
		p.levels = append(p.levels, &tapLevel{start: len(p.b.cases)})
	}
	return p.levels[depth]
}

// point records a test point at depth; m is tapPoint's match.
func (p *tap) point(depth int, m []string) error {
	p.seen = true
	if err := p.close(depth); err != nil {
		return err
	}
	l := p.level(depth)
	l.points++
	desc, directive := splitDirective(m[3])
	c := Case{Name: desc, Status: StatusPassed}
	if c.Name == "" {
		c.Name = "#" + m[2]
	}
	word, reason, _ := strings.Cut(directive, " ")
	switch word = strings.ToLower(word); {
	case strings.HasPrefix(word, "skip") || strings.HasPrefix(word, "todo"):
		c.Status, c.Message = StatusSkipped, strings.TrimSpace(word+" "+reason)
	case m[1] != "":
		c.Status = StatusFailed
	}
	// The subtests' cases follow the level's start: they belong to c.
	children := p.b.cases[min(p.childStart(depth), len(p.b.cases)):]
	failing := false
	for i := range children {
		children[i].Path = append([]string{c.Name}, children[i].Path...)
		failing = failing || children[i].Status.Failing()
	}
	if len(p.levels) > depth+1 {
		p.levels = p.levels[:depth+1]
	}
	if len(children) > 0 && (!c.Status.Failing() || failing) {
		return nil
	}
	if len(children) > 0 {
		c.Message = "a subtest failed or its plan was not met"
	}
	p.last, p.depth = len(p.b.cases), depth
	return p.b.add(c)
}

// childStart is where the cases of depth's subtests begin.
func (p *tap) childStart(depth int) int {
	if len(p.levels) > depth+1 {
		return p.levels[depth+1].start
	}
	return len(p.b.cases)
}

// close checks the plans of the levels deeper than depth, deepest first.
func (p *tap) close(depth int) error {
	for d := len(p.levels) - 1; d > depth; d-- {
		if err := p.checkPlan(p.levels[d]); err != nil {
			return err
		}
	}
	return nil
}

// checkPlan reports test points the plan announced that never came.
func (p *tap) checkPlan(l *tapLevel) error {
	if !l.hasPlan || l.points >= l.planned || p.bailed {
		return nil
	}
	l.hasPlan = false
	return p.b.add(Case{
		Name: "(missing tests)", Status: StatusErrored,
		Message: fmt.Sprintf("the plan announced %d tests but %d ran", l.planned, l.points),
	})
}

// endYAML attaches a finished YAML block to its test point.
func (p *tap) endYAML() {
	if p.yaml == nil {
		return
	}
	y := p.yaml.String()
	p.yaml = nil
	if p.last < 0 || p.last >= len(p.b.cases) {
		return
	}
	c := &p.b.cases[p.last]
	p.last = -1
	if !c.Status.Failing() {
		return
	}
	c.Detail = p.b.keep(strings.TrimSpace(y))
	if msg := yamlValue(y, "message", "error"); msg != "" && c.Message == "" {
		c.Message = oneLine(msg)
	}
	if m := tapLocation.FindStringSubmatch(yamlValue(y, "location")); m != nil && c.File == "" {
		c.File, c.Line = m[1], atoi(m[2])
	}
}

// splitDirective splits a description at its first unescaped "#" and
// unescapes it.
func splitDirective(s string) (desc, directive string) {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		switch {
		case s[i] == '\\' && i+1 < len(s) && (s[i+1] == '#' || s[i+1] == '\\'):
			i++
			b.WriteByte(s[i])
		case s[i] == '#':
			return strings.TrimSpace(b.String()), strings.TrimSpace(s[i+1:])
		default:
			b.WriteByte(s[i])
		}
	}
	return strings.TrimSpace(b.String()), ""
}

// yamlValue returns the first top-level key of keys in a YAML block: a
// plain or quoted scalar, or the first line of a block scalar. It is not a
// YAML parser, and need not be: it only picks out a message.
func yamlValue(y string, keys ...string) string {
	lines := strings.Split(y, "\n")
	for _, key := range keys {
		for i, l := range lines {
			v, ok := strings.CutPrefix(l, key+":")
			if !ok {
				continue
			}
			v = strings.TrimSpace(v)
			if v == "" || v[0] == '|' || v[0] == '>' {
				return nextIndented(lines[i+1:])
			}
			if u, err := strconv.Unquote(v); err == nil {
				return u
			}
			return strings.Trim(v, `'`)
		}
	}
	return ""
}

// nextIndented is the first non-blank line of a block scalar.
func nextIndented(lines []string) string {
	for _, l := range lines {
		if !strings.HasPrefix(l, " ") {
			return ""
		}
		if t := strings.TrimSpace(l); t != "" {
			return t
		}
	}
	return ""
}
