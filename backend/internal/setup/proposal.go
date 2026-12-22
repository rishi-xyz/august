package setup

import (
	"errors"
	"io/fs"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/august-dev/august/backend/internal/github"
	"github.com/august-dev/august/backend/internal/store"

	"github.com/august-dev/august/runner/config"
	"github.com/august-dev/august/runner/detect"
)

// Note is why a proposal sets one field; its JSON is SetupNote's.
type Note struct {
	Field  string `json:"field"`
	Reason string `json:"reason"`
}

// proposal is a proposed august.yml and what it was built from.
type proposal struct {
	Config config.Config
	Source store.SetupSource
	Notes  []Note
	// CurrentPath and CurrentContent are the repository's own august.yml;
	// Problem says why it could not be used.
	CurrentPath, CurrentContent string
	Problem                     string
}

// detected proposes what a run would use today: the repository's august.yml,
// if any, over what detection finds.
func detected(files *github.Files) (proposal, error) {
	p := proposal{Source: store.SetupSourceDetection, Notes: []Note{}}
	file, name, err := config.Load(files)
	if ce, ok := errors.AsType[*config.Error](err); ok {
		name, p.Problem = ce.File, ce.Error()
	} else if err != nil {
		return proposal{}, err
	}
	if name != "" {
		p.CurrentPath, p.CurrentContent = name, readText(files, name, config.MaxSize)
	}
	c, reasons := detect.Resolve(detect.Detect(files), file)
	p.Config = c
	for _, r := range reasons {
		p.Notes = append(p.Notes, Note{Field: r.Field, Reason: r.Evidence})
	}
	return p, nil
}

// warnings are what a person must look at before using the proposal.
func (p proposal) warnings() []string {
	out := []string{}
	if p.Problem != "" {
		out = append(out, "The repository's file can't be used as it is: "+clean(p.Problem))
	}
	if p.Config.App.Port == 0 {
		out = append(out, "August couldn't tell which port the app listens on. Set app.port, or a run stops before testing.")
	}
	b := p.Config.App.Build
	if b.Dockerfile == "" && b.Compose == "" && b.Preset == "" {
		out = append(out, "August couldn't tell how to build the app. Set app.build to a Dockerfile, a compose file or a preset.")
	}
	return out
}

// description is what the model sees of a repository.
type description struct {
	Root     []string   `json:"root"`
	Files    []textFile `json:"files"`
	Detected string     `json:"detected_config"`
	Evidence []Note     `json:"evidence"`
	Current  *textFile  `json:"current_config,omitempty"`
	Problem  string     `json:"current_config_problem,omitempty"`
}

// textFile is one file, or the first part of it.
type textFile struct {
	Path    string `json:"path"`
	Content string `json:"content"`
}

// Limits on what the model sees.
const (
	maxRootNames = 200
	maxText      = 16 << 10
	maxWorkflows = 3
)

// describedFiles say how the app is built, started and tested. Only these
// leave for the model provider, never a real .env.
var describedFiles = []string{
	"package.json", "pyproject.toml", "requirements.txt", "Gemfile", "go.mod", "composer.json", "Makefile", "Procfile", "Dockerfile",
	"compose.yaml", "compose.yml", "docker-compose.yml", "docker-compose.yaml", ".devcontainer/devcontainer.json",
	"prisma/schema.prisma", "playwright.config.ts", "playwright.config.js", "README.md",
}

// envSamples list the variables an app reads. Their values are dropped:
// people do put real ones there.
var envSamples = []string{".env.example", ".env.sample", ".env.template", ".env.test.example"}

const workflowsDir = ".github/workflows"

// describe collects what the model needs to refine p.
func describe(files *github.Files, p proposal) description {
	d := description{Evidence: p.Notes, Problem: p.Problem, Root: []string{}, Files: []textFile{}}
	if y, err := p.Config.YAML(); err == nil {
		d.Detected = string(y)
	}
	if p.CurrentPath != "" {
		d.Current = &textFile{Path: p.CurrentPath, Content: cut(p.CurrentContent, maxText)}
	}
	root, _ := files.ReadDir(".") // a failure shows in files.Err
	for _, e := range root[:min(len(root), maxRootNames)] {
		name := e.Name()
		if e.IsDir() {
			name += "/"
		}
		d.Root = append(d.Root, name)
	}
	for _, name := range slices.Concat(describedFiles, workflows(files)) {
		if text := readText(files, name, maxText); text != "" {
			d.Files = append(d.Files, textFile{Path: name, Content: text})
		}
	}
	for _, name := range envSamples {
		if names := variableNames(readText(files, name, maxText)); names != "" {
			d.Files = append(d.Files, textFile{Path: name, Content: names})
		}
	}
	return d
}

// workflows are the first few GitHub Actions workflows: CI often holds the
// commands that set the app up and test it.
func workflows(files *github.Files) []string {
	entries, _ := files.ReadDir(workflowsDir) // most repositories have none
	var out []string
	for _, e := range entries {
		if ext := path.Ext(e.Name()); (ext == ".yml" || ext == ".yaml") && len(out) < maxWorkflows {
			out = append(out, workflowsDir+"/"+e.Name())
		}
	}
	return out
}

// readText is the first limit bytes of a file as text, or "" when it is
// missing or cannot be read.
func readText(files fs.FS, name string, limit int) string {
	b, err := fs.ReadFile(files, name)
	if err != nil {
		return ""
	}
	return cut(clean(string(b)), limit)
}

// cut shortens s to limit bytes, on a character boundary.
func cut(s string, limit int) string {
	if len(s) <= limit {
		return s
	}
	return strings.ToValidUTF8(s[:limit], "")
}

// clean makes s storable text: valid UTF-8 without NUL.
func clean(s string) string {
	return strings.ReplaceAll(strings.ToValidUTF8(s, "\uFFFD"), "\x00", "")
}

var variableRe = regexp.MustCompile(`(?m)^\s*(?:export\s+)?([A-Za-z_][A-Za-z0-9_]*)\s*=`)

// variableNames lists the variables an env file sets, one per line.
func variableNames(env string) string {
	var names []string
	for _, m := range variableRe.FindAllStringSubmatch(env, -1) {
		names = append(names, m[1])
	}
	return strings.Join(names, "\n")
}
