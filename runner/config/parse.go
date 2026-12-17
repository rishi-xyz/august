package config

import (
	"errors"
	"fmt"
	"io/fs"
	"regexp"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v4"

	"github.com/august-dev/august/runner/result"
)

// Paths are where the file may live, relative to the repository root.
var Paths = []string{"august.yml", ".github/august.yml"}

// MaxSize bounds the file, so a hostile repository cannot exhaust memory.
const MaxSize = 256 << 10

// Problem is one thing wrong with the file.
type Problem struct {
	// Path is the field, such as "app.port"; empty for the whole file.
	Path string
	// Line is 1-based; zero when unknown.
	Line    int
	Message string
}

func (p Problem) String() string {
	var b strings.Builder
	if p.Line > 0 {
		fmt.Fprintf(&b, "line %d: ", p.Line)
	}
	if p.Path != "" {
		b.WriteString(p.Path + ": ")
	}
	b.WriteString(p.Message)
	return b.String()
}

// Error lists every problem found in a file.
type Error struct {
	File     string
	Problems []Problem
}

func (e *Error) Error() string {
	lines := make([]string, len(e.Problems))
	for i, p := range e.Problems {
		lines[i] = p.String()
	}
	return fmt.Sprintf("%s: %d problem(s): %s", e.File, len(e.Problems), strings.Join(lines, "; "))
}

// maxProblems bounds the problems a blocker lists.
const maxProblems = 20

// Blocker turns the problems into the finding that stops the run.
func (e *Error) Blocker() result.Blocker {
	var b strings.Builder
	for i, p := range e.Problems {
		if i == maxProblems {
			fmt.Fprintf(&b, "- and %d more\n", len(e.Problems)-maxProblems)
			break
		}
		b.WriteString("- " + result.CodeSpan(p.String(), 300) + "\n")
	}
	return result.Blocker{
		Step:         result.StepConfig,
		Title:        e.File + " is invalid",
		Detail:       b.String(),
		SuggestedFix: "Fix these problems in `" + e.File + "` and push again. The reference is in the August docs under august.yml.",
	}
}

// Load reads the config from the repository in root. It returns (nil, "",
// nil) when there is no file, and an *Error for an invalid one, or when
// both paths exist.
func Load(root fs.FS) (*Config, string, error) {
	var found []string
	for _, p := range Paths {
		if _, err := fs.Stat(root, p); err == nil {
			found = append(found, p)
		}
	}
	switch len(found) {
	case 0:
		return nil, "", nil
	case 1:
	default:
		return nil, "", &Error{File: found[0], Problems: []Problem{{Message: "found both " + strings.Join(found, " and ") + "; keep one"}}}
	}
	c, err := LoadFile(root, found[0])
	return c, found[0], err
}

// LoadFile reads and parses the config at name, a slash path in root. It
// returns an *Error for an invalid file, and fs errors as they are.
func LoadFile(root fs.FS, name string) (*Config, error) {
	info, err := fs.Stat(root, name)
	if err != nil {
		return nil, err
	}
	if info.Size() > MaxSize {
		return nil, &Error{File: name, Problems: []Problem{{Message: fmt.Sprintf("the file is %d bytes; the limit is %d", info.Size(), MaxSize)}}}
	}
	data, err := fs.ReadFile(root, name)
	if err != nil {
		return nil, err
	}
	return Parse(name, data)
}

// Parse decodes and validates a file. Unknown keys are errors, except keys
// starting with "x-", which are left for extensions.
func Parse(file string, data []byte) (*Config, error) {
	var root yaml.Node
	if err := yaml.Unmarshal(data, &root); err != nil {
		return nil, &Error{File: file, Problems: []Problem{syntaxProblem(err)}}
	}
	if len(root.Content) == 0 {
		return nil, &Error{File: file, Problems: []Problem{{Message: "the file is empty; it needs at least version: 1"}}}
	}
	dropExtensions(&root)
	var c Config
	// Decoding the tree, not re-encoded text, keeps the file's line numbers.
	if err := root.Load(&c, yaml.WithKnownFields()); err != nil {
		return nil, &Error{File: file, Problems: decodeProblems(err)}
	}
	if ps := c.validate(lines(&root)); len(ps) > 0 {
		return nil, &Error{File: file, Problems: ps}
	}
	return &c, nil
}

// dropExtensions removes "x-" keys from every mapping.
func dropExtensions(n *yaml.Node) {
	if n.Kind == yaml.MappingNode {
		kept := n.Content[:0]
		for i := 0; i+1 < len(n.Content); i += 2 {
			if !strings.HasPrefix(n.Content[i].Value, "x-") {
				kept = append(kept, n.Content[i], n.Content[i+1])
			}
		}
		n.Content = kept
	}
	for _, c := range n.Content {
		dropExtensions(c)
	}
}

// lines maps each field path ("app.port", "users[1].email") to its line,
// so validation problems can point at the source.
func lines(root *yaml.Node) map[string]int {
	out := map[string]int{}
	var walk func(n *yaml.Node, path string)
	walk = func(n *yaml.Node, path string) {
		if path != "" {
			if _, ok := out[path]; !ok {
				out[path] = n.Line
			}
		}
		switch n.Kind {
		case yaml.DocumentNode:
			for _, c := range n.Content {
				walk(c, path)
			}
		case yaml.MappingNode:
			for i := 0; i+1 < len(n.Content); i += 2 {
				out[join(path, n.Content[i].Value)] = n.Content[i].Line
				walk(n.Content[i+1], join(path, n.Content[i].Value))
			}
		case yaml.SequenceNode:
			for i, c := range n.Content {
				walk(c, path+"["+strconv.Itoa(i)+"]")
			}
		}
	}
	walk(root, "")
	return out
}

func join(path, key string) string {
	if path == "" {
		return key
	}
	return path + "." + key
}

var lineRe = regexp.MustCompile(`^(?:yaml: )?line (\d+): (.*)$`)

func syntaxProblem(err error) Problem {
	msg := err.Error()
	if m := lineRe.FindStringSubmatch(msg); m != nil {
		n, _ := strconv.Atoi(m[1])
		return Problem{Line: n, Message: m[2]}
	}
	return Problem{Message: strings.TrimPrefix(msg, "yaml: ")}
}

// decodeProblems splits a decode error into one problem per field.
func decodeProblems(err error) []Problem {
	var le *yaml.LoadErrors
	if !errors.As(err, &le) {
		return []Problem{syntaxProblem(err)}
	}
	ps := make([]Problem, len(le.Errors))
	for i, e := range le.Errors {
		ps[i] = Problem{Line: e.Mark.Line, Message: e.Message}
	}
	return ps
}
