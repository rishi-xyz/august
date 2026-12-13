// Package compose reads the parts of a Docker Compose file August uses to
// boot an app: each service's image or build, command, environment,
// dependencies and health check. Keys that make no sense in a sandbox
// (ports, volumes, networks) are skipped and listed in File.Ignored, not
// refused: a compose file written for local development should still boot.
package compose

import (
	"errors"
	"fmt"
	"maps"
	"path"
	"regexp"
	"slices"
	"strings"
	"time"

	"go.yaml.in/yaml/v4"

	"github.com/august-dev/august/runner/sandbox"
)

// MaxSize bounds a compose file.
const MaxSize = 256 << 10

// File is a parsed compose file.
type File struct {
	Services map[string]Service
	// Ignored lists "service.key" entries that were skipped.
	Ignored []string
}

// Service is one compose service.
type Service struct {
	// Image is the image to run, or to tag the build with.
	Image string
	// Build is set when the service is built from the repository.
	Build *Build
	// Entrypoint and Command override the image's; nil keeps it.
	Entrypoint, Command []string
	Environment         map[string]string
	DependsOn           []Dependency
	Healthcheck         *Healthcheck
	// Ports are as written ("3000:3000"); August reads them only to find
	// the app's port: nothing is published from a sandbox.
	Ports []string
}

// Build is where a service's image is built from, inside the repository.
type Build struct {
	// Context is a directory relative to the repository root.
	Context string
	// Dockerfile is relative to Context.
	Dockerfile string
	Args       map[string]string
}

// Dependency is a service to start first, and whether to wait until it is
// healthy (condition service_healthy) or only started.
type Dependency struct {
	Service string
	Healthy bool
}

// Healthcheck is the service's readiness command.
type Healthcheck struct {
	// Test is the command; a CMD-SHELL test is wrapped in sh -c.
	Test              []string
	Interval, Timeout time.Duration
	Retries           int
}

// supported are the service keys August reads; others are ignored.
var supported = []string{"image", "build", "command", "entrypoint", "environment", "depends_on", "healthcheck", "ports"}

// Parse reads a compose file. dir is the file's directory in the repository
// (build contexts are relative to it), and env answers ${VAR}
// interpolation; unset variables take their default or "".
func Parse(b []byte, dir string, env map[string]string) (*File, error) {
	if len(b) > MaxSize {
		return nil, fmt.Errorf("the compose file is larger than %d KiB", MaxSize>>10)
	}
	var raw struct {
		Services map[string]map[string]any `yaml:"services"`
	}
	if err := yaml.Unmarshal(b, &raw); err != nil {
		return nil, fmt.Errorf("the compose file is not valid YAML: %w", err)
	}
	if len(raw.Services) == 0 {
		return nil, errors.New("the compose file has no services")
	}
	f := &File{Services: map[string]Service{}}
	var errs []error
	for _, name := range slices.Sorted(maps.Keys(raw.Services)) {
		s, err := f.service(name, raw.Services[name], dir, env)
		if err != nil {
			errs = append(errs, fmt.Errorf("services.%s: %w", name, err))
			continue
		}
		if s != nil {
			f.Services[name] = *s
		}
	}
	if err := errors.Join(errs...); err != nil {
		return nil, err
	}
	return f, f.checkDependencies()
}

// service reads one service; nil when its profiles keep it out of a
// default `docker compose up`.
func (f *File) service(name string, m map[string]any, dir string, env map[string]string) (*Service, error) {
	if _, ok := m["profiles"]; ok {
		f.Ignored = append(f.Ignored, name+" (has profiles)")
		return nil, nil //nolint:nilnil // a skipped service is not an error
	}
	if !sandbox.ValidName(name) {
		return nil, errors.New("service names must be host names: lowercase letters, digits and dashes")
	}
	for _, k := range slices.Sorted(maps.Keys(m)) {
		if !slices.Contains(supported, k) {
			f.Ignored = append(f.Ignored, name+"."+k)
		}
	}
	m = interpolate(m, env).(map[string]any)
	s := &Service{Image: str(m["image"]), Environment: stringMap(m["environment"]), Ports: texts(list(m["ports"]))}
	var err error
	if s.Command, err = command(m["command"]); err != nil {
		return nil, fmt.Errorf("command: %w", err)
	}
	if s.Entrypoint, err = command(m["entrypoint"]); err != nil {
		return nil, fmt.Errorf("entrypoint: %w", err)
	}
	if s.Build, err = build(m["build"], dir); err != nil {
		return nil, fmt.Errorf("build: %w", err)
	}
	if s.DependsOn, err = dependsOn(m["depends_on"]); err != nil {
		return nil, fmt.Errorf("depends_on: %w", err)
	}
	if s.Healthcheck, err = healthcheck(m["healthcheck"]); err != nil {
		return nil, fmt.Errorf("healthcheck: %w", err)
	}
	if s.Image == "" && s.Build == nil {
		return nil, errors.New("needs an image or a build")
	}
	return s, nil
}

// checkDependencies refuses unknown services and cycles.
func (f *File) checkDependencies() error {
	_, err := f.Order()
	return err
}

// Order returns the service names so that each comes after its
// dependencies, alphabetical where the order is free.
func (f *File) Order() ([]string, error) {
	var order []string
	state := map[string]int{} // 1 visiting, 2 done
	var visit func(name string, from []string) error
	visit = func(name string, from []string) error {
		s, ok := f.Services[name]
		switch {
		case !ok:
			return fmt.Errorf("services.%s: depends on %q, which is not a service", from[len(from)-1], name)
		case state[name] == 2:
			return nil
		case state[name] == 1:
			return fmt.Errorf("services depend on each other in a cycle: %s", strings.Join(append(from, name), " → "))
		}
		state[name] = 1
		for _, d := range s.DependsOn {
			if err := visit(d.Service, append(from, name)); err != nil {
				return err
			}
		}
		state[name] = 2
		order = append(order, name)
		return nil
	}
	for _, name := range slices.Sorted(maps.Keys(f.Services)) {
		if err := visit(name, nil); err != nil {
			return nil, err
		}
	}
	return order, nil
}

func build(v any, dir string) (*Build, error) {
	var b Build
	switch t := v.(type) {
	case nil:
		return nil, nil //nolint:nilnil // no build is not an error
	case string:
		b.Context = t
	case map[string]any:
		b.Context, b.Dockerfile, b.Args = str(t["context"]), str(t["dockerfile"]), stringMap(t["args"])
	default:
		return nil, errors.New("must be a path or a map")
	}
	if b.Context == "" {
		b.Context = "."
	}
	if strings.Contains(b.Context, "://") || strings.HasPrefix(b.Context, "git@") {
		return nil, errors.New("builds use the repository, not a remote context")
	}
	b.Context = path.Clean(path.Join(dir, b.Context))
	if b.Dockerfile == "" {
		b.Dockerfile = "Dockerfile"
	}
	if inside(b.Context) != nil || inside(path.Join(b.Context, b.Dockerfile)) != nil {
		return nil, errors.New("the context and Dockerfile must be inside the repository")
	}
	return &b, nil
}

// inside refuses paths that leave the repository.
func inside(p string) error {
	p = path.Clean(p)
	if path.IsAbs(p) || p == ".." || strings.HasPrefix(p, "../") {
		return fmt.Errorf("%q is outside the repository", p)
	}
	return nil
}

func dependsOn(v any) ([]Dependency, error) {
	var deps []Dependency
	switch t := v.(type) {
	case nil:
	case []any:
		for _, d := range t {
			deps = append(deps, Dependency{Service: str(d)})
		}
	case map[string]any:
		for _, name := range slices.Sorted(maps.Keys(t)) {
			cond := ""
			if m, ok := t[name].(map[string]any); ok {
				cond = str(m["condition"])
			}
			deps = append(deps, Dependency{Service: name, Healthy: cond == "service_healthy"})
		}
	default:
		return nil, errors.New("must be a list or a map")
	}
	return deps, nil
}

func healthcheck(v any) (*Healthcheck, error) {
	m, ok := v.(map[string]any)
	if v == nil || (ok && m["disable"] == true) {
		return nil, nil //nolint:nilnil // no health check is not an error
	}
	if !ok {
		return nil, errors.New("must be a map")
	}
	test, err := healthTest(m["test"])
	if err != nil || test == nil {
		return nil, err
	}
	h := &Healthcheck{Test: test, Interval: 5 * time.Second, Timeout: 10 * time.Second, Retries: 30}
	for key, d := range map[string]*time.Duration{"interval": &h.Interval, "timeout": &h.Timeout} {
		if s := str(m[key]); s != "" {
			v, err := time.ParseDuration(s)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", key, err)
			}
			*d = v
		}
	}
	if r, ok := m["retries"].(int); ok && r > 0 {
		h.Retries = r
	}
	return h, nil
}

// healthTest reads a health check's test as a command; nil when the test
// is NONE (the check is disabled).
func healthTest(v any) ([]string, error) {
	switch t := v.(type) {
	case string:
		return []string{"sh", "-c", t}, nil
	case []any:
		args := texts(t)
		switch {
		case len(args) == 0 || args[0] == "NONE":
			return nil, nil
		case args[0] == "CMD-SHELL" && len(args) == 2:
			return []string{"sh", "-c", args[1]}, nil
		case args[0] == "CMD" && len(args) > 1:
			return args[1:], nil
		}
		return nil, errors.New(`test must be ["CMD", …], ["CMD-SHELL", "…"] or a string`)
	}
	return nil, errors.New("needs a test")
}

// command reads a command as compose writes it: a list, or a string split
// on spaces (compose splits shell-style; quotes are not supported here).
func command(v any) ([]string, error) {
	switch t := v.(type) {
	case nil:
		return nil, nil
	case string:
		if strings.ContainsAny(t, `"'`) {
			return []string{"sh", "-c", t}, nil
		}
		return strings.Fields(t), nil
	case []any:
		return texts(t), nil
	}
	return nil, errors.New("must be a string or a list")
}

// stringMap reads a map or a list of KEY=VALUE.
func stringMap(v any) map[string]string {
	out := map[string]string{}
	switch t := v.(type) {
	case map[string]any:
		for k, val := range t {
			out[k] = str(val)
		}
	case []any:
		for _, e := range t {
			k, val, _ := strings.Cut(str(e), "=")
			out[k] = val
		}
	}
	return out
}

func list(v any) []any {
	l, _ := v.([]any)
	return l
}

func texts(l []any) []string {
	out := make([]string, len(l))
	for i, v := range l {
		out[i] = str(v)
	}
	return out
}

// str renders a scalar as compose does: numbers and booleans as text.
func str(v any) string {
	switch t := v.(type) {
	case nil:
		return ""
	case string:
		return t
	}
	return fmt.Sprint(v)
}

var varRe = regexp.MustCompile(`\$\$|\$\{([A-Za-z_][A-Za-z0-9_]*)(?:(:?[-?])([^}]*))?\}|\$([A-Za-z_][A-Za-z0-9_]*)`)

// interpolate replaces ${VAR}, ${VAR:-default}, ${VAR-default} and $VAR in
// every string; $$ is a literal $.
func interpolate(v any, env map[string]string) any {
	switch t := v.(type) {
	case string:
		return varRe.ReplaceAllStringFunc(t, func(m string) string {
			if m == "$$" {
				return "$"
			}
			g := varRe.FindStringSubmatch(m)
			name, op, def := g[1], g[2], g[3]
			if name == "" {
				name = g[4]
			}
			val, set := env[name]
			switch {
			case op == ":-" && val == "", op == "-" && !set:
				return def
			}
			return val
		})
	case []any:
		out := make([]any, len(t))
		for i, e := range t {
			out[i] = interpolate(e, env)
		}
		return out
	case map[string]any:
		out := make(map[string]any, len(t))
		for k, e := range t {
			out[k] = interpolate(e, env)
		}
		return out
	}
	return v
}
