// Package detect guesses how to build, boot and test a repository from its
// files, for when august.yml is absent or leaves fields out
// (.docs/03-architecture/sandbox.md#boot-process). Every guess records its
// evidence, so the dashboard can show why, and the owner can pin it in
// august.yml.
//
// Pass the checkout as an fs.FS rooted with os.Root (Root.FS), so symlinks
// in the repository cannot lead outside it.
package detect

import (
	"bufio"
	"bytes"
	"encoding/json"
	"io/fs"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"go.yaml.in/yaml/v4"

	"github.com/august-dev/august/runner/config"
)

// Defaults applied when nothing says otherwise.
const (
	DefaultHealthPath    = "/"
	DefaultHealthTimeout = 2 * time.Minute
	DefaultRunTimeout    = 30 * time.Minute
)

// maxRead bounds each file detection reads.
const maxRead = 1 << 20

// Reason is one guess and its evidence.
type Reason struct {
	Field    string // e.g. "app.port"
	Value    string
	Evidence string // e.g. "next in package.json"
}

// Result is the detected config and why.
type Result struct {
	Config  config.Config
	Reasons []Reason
}

// detector accumulates a Result while reading the repository.
type detector struct {
	fsys fs.FS
	r    Result
}

func (d *detector) set(field, value, evidence string) {
	d.r.Reasons = append(d.r.Reasons, Reason{Field: field, Value: value, Evidence: evidence})
}

func (d *detector) exists(name string) bool {
	_, err := fs.Stat(d.fsys, name)
	return err == nil
}

// read returns a file's content, or nil if it is missing or too large.
func (d *detector) read(name string) []byte {
	info, err := fs.Stat(d.fsys, name)
	if err != nil || !info.Mode().IsRegular() || info.Size() > maxRead {
		return nil
	}
	b, err := fs.ReadFile(d.fsys, name)
	if err != nil {
		return nil
	}
	return b
}

// Detect inspects the repository in fsys.
func Detect(fsys fs.FS) Result {
	d := &detector{fsys: fsys}
	d.r.Config.Version = config.Version
	switch {
	case d.exists("package.json"):
		d.node()
	case d.exists("manage.py") || d.exists("requirements.txt") || d.exists("pyproject.toml"):
		d.python()
	case d.exists("Gemfile"):
		d.ruby()
	case d.exists("go.mod"):
		d.golang()
	}
	d.containers()
	return d.r
}

// stack records a preset with its port, start command and evidence.
func (d *detector) stack(preset string, port int, start, evidence string) {
	app := &d.r.Config.App
	app.Build.Preset = preset
	d.set("app.build.preset", preset, evidence)
	if port != 0 {
		app.Port = port
		d.set("app.port", strconv.Itoa(port), evidence)
	}
	if start != "" {
		app.Start = start
		d.set("app.start", start, evidence)
	}
}

func (d *detector) service(name, evidence string) {
	if d.r.Config.Services == nil {
		d.r.Config.Services = map[string]config.Service{}
	}
	if _, ok := d.r.Config.Services[name]; !ok {
		d.r.Config.Services[name] = config.Service{}
		d.set("services."+name, "{}", evidence)
	}
}

func (d *detector) setup(cmd, evidence string) {
	d.r.Config.Setup = append(d.r.Config.Setup, cmd)
	d.set("setup", cmd, evidence)
}

// containers prefers the repository's own Dockerfile or compose file over a
// preset, keeping the detected port unless the file names one. The image's
// own command then starts the app, so a preset's start command is dropped.
func (d *detector) containers() {
	defer func() {
		if d.r.Config.App.Build.Preset == "" && d.r.Config.App.Start != "" {
			d.r.Config.App.Start = ""
			d.r.Reasons = slices.DeleteFunc(d.r.Reasons, func(r Reason) bool { return r.Field == "app.start" || r.Field == "app.build.preset" })
		}
	}()
	for _, name := range []string{"compose.yaml", "compose.yml", "docker-compose.yml", "docker-compose.yaml"} {
		if b := d.read(name); b != nil {
			d.compose(name, b)
			return
		}
	}
	if b := d.read("Dockerfile"); b != nil {
		app := &d.r.Config.App
		app.Build = config.Build{Dockerfile: "Dockerfile"}
		d.set("app.build.dockerfile", "Dockerfile", "Dockerfile at the repository root")
		if port := exposed(b); port != 0 {
			app.Port = port
			d.set("app.port", strconv.Itoa(port), "EXPOSE in Dockerfile")
		}
	}
}

// compose picks the service that is built from the repository and
// publishes a port.
func (d *detector) compose(file string, b []byte) {
	var f struct {
		Services map[string]struct {
			Build any      `yaml:"build"`
			Ports []string `yaml:"ports"`
		} `yaml:"services"`
	}
	if yaml.Unmarshal(b, &f) != nil {
		return
	}
	names := make([]string, 0, len(f.Services))
	for name := range f.Services {
		names = append(names, name)
	}
	slices.Sort(names)
	for _, name := range names {
		s := f.Services[name]
		if s.Build == nil || len(s.Ports) == 0 {
			continue
		}
		app := &d.r.Config.App
		app.Build = config.Build{Compose: file, Service: name}
		d.set("app.build.compose", file+" service "+name, "the built service that publishes a port in "+file)
		if port := containerPort(s.Ports[0]); port != 0 {
			app.Port = port
			d.set("app.port", strconv.Itoa(port), "ports of "+name+" in "+file)
		}
		return
	}
}

var exposeRe = regexp.MustCompile(`(?i)^\s*EXPOSE\s+(\d+)`)

// exposed is the first port a Dockerfile exposes.
func exposed(dockerfile []byte) int {
	sc := bufio.NewScanner(bytes.NewReader(dockerfile))
	for sc.Scan() {
		if m := exposeRe.FindStringSubmatch(sc.Text()); m != nil {
			port, _ := strconv.Atoi(m[1])
			return port
		}
	}
	return 0
}

// containerPort reads the container side of a compose port mapping such as
// "8080:3000" or "127.0.0.1:8080:3000/tcp".
func containerPort(mapping string) int {
	mapping, _, _ = strings.Cut(mapping, "/")
	parts := strings.Split(mapping, ":")
	port, err := strconv.Atoi(parts[len(parts)-1])
	if err != nil || port < 1 || port > 65535 {
		return 0
	}
	return port
}

// packageJSON is the part of package.json detection reads.
type packageJSON struct {
	Scripts         map[string]string `json:"scripts"`
	Dependencies    map[string]string `json:"dependencies"`
	DevDependencies map[string]string `json:"devDependencies"`
}

func (p packageJSON) has(dep string) bool {
	_, a := p.Dependencies[dep]
	_, b := p.DevDependencies[dep]
	return a || b
}

func parseJSON(b []byte, v any) bool { return b != nil && json.Unmarshal(b, v) == nil }
