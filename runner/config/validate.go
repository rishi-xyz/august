package config

import (
	"fmt"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/august-dev/august/runner/report"
	"github.com/august-dev/august/runner/sandbox"
)

// Allowed values. Severities must match the Severity enum in
// api/openapi.yaml (a test checks).
var (
	Presets     = []string{"node", "python", "ruby", "go"}
	ServiceKind = []string{"postgres", "mysql", "redis", "mailpit", "oidc"}
	Severities  = []string{"critical", "high", "medium", "low", "info"}
	DynamicScan = []string{DynamicOff, "passive"}
	ReportKinds = report.Formats
)

// Bounds.
const (
	MaxHealthTimeout = 30 * time.Minute
	MinRunTimeout    = time.Minute
	MaxExploreFlows  = 50
)

var (
	envRe     = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]{0,127}$`)
	secretRe  = regexp.MustCompile(`^[A-Z][A-Z0-9_]{0,127}$`)
	roleRe    = regexp.MustCompile(`^[a-z][a-z0-9_-]{0,63}$`)
	versionRe = regexp.MustCompile(`^[0-9][0-9a-z.-]{0,31}$`)
	emailRe   = regexp.MustCompile(`^[^@\s]+@[^@\s]+\.[^@\s]+$`)
)

// ValidSecretName reports whether august.yml may name a secret so: capital
// letters, digits and underscores, starting with a letter.
func ValidSecretName(name string) bool { return secretRe.MatchString(name) }

// checker collects problems, each pointed at its line.
type checker struct {
	lines    map[string]int
	problems []Problem
}

func (k *checker) add(field, format string, a ...any) {
	k.problems = append(k.problems, Problem{Path: field, Line: k.lines[field], Message: fmt.Sprintf(format, a...)})
}

// Validate returns every problem with c, for a config that did not come
// from a file (such as a resolved one); the problems have no line numbers.
func (c *Config) Validate() []Problem { return c.validate(nil) }

// validate returns every problem with c; lines maps fields to lines.
func (c *Config) validate(lines map[string]int) []Problem {
	k := &checker{lines: lines}
	switch {
	case c.Version == 0:
		k.add("version", "is required; write version: %d", Version)
	case c.Version != Version:
		k.add("version", "%d is not supported; this runner reads version %d", c.Version, Version)
	}
	k.app(c.App)
	k.services(c.Services)
	if _, ok := c.Services["oidc"]; ok && len(c.Users) == 0 {
		k.add("services.oidc", "needs test users to sign in as: list them under users")
	}
	for i, s := range c.Setup {
		if strings.TrimSpace(s) == "" {
			k.add(fmt.Sprintf("setup[%d]", i), "is empty")
		}
	}
	k.users(c.Users)
	k.auth(c.Auth)
	k.suites(c.Tests)
	k.flows(c.Flows)
	k.security(c.Security)
	for i, h := range c.Network.Allow {
		if err := sandbox.ValidateHost(h); err != nil {
			k.add(fmt.Sprintf("network.allow[%d]", i), "%s", strings.TrimPrefix(err.Error(), sandbox.ErrInvalid.Error()+": "))
		}
	}
	if t := time.Duration(c.Limits.Timeout); t != 0 && (t < MinRunTimeout || t > sandbox.MaxTTL) {
		k.add("limits.timeout", "%s is outside %s to %s", t, MinRunTimeout, sandbox.MaxTTL)
	}
	return k.problems
}

func (k *checker) app(a App) {
	k.build(a.Build)
	if a.Port < 0 || a.Port > 65535 {
		k.add("app.port", "%d is not a port (1 to 65535)", a.Port)
	}
	k.urlPath("app.health.path", a.Health.Path)
	if t := time.Duration(a.Health.Timeout); t < 0 || t > MaxHealthTimeout {
		k.add("app.health.timeout", "%s is outside 0 to %s", t, MaxHealthTimeout)
	}
	for name := range a.Env {
		if !envRe.MatchString(name) {
			k.add("app.env."+name, "is not a valid environment variable name")
		}
	}
	for i, s := range a.Secrets {
		field := fmt.Sprintf("app.secrets[%d]", i)
		k.secret(field, s)
		if _, ok := a.Env[s]; ok {
			k.add(field, "%s is also set in app.env; a secret must not be inlined", s)
		}
		if slices.Index(a.Secrets, s) != i {
			k.add(field, "%s is listed twice", s)
		}
	}
}

func (k *checker) build(b Build) {
	ways := 0
	for _, w := range []string{b.Dockerfile, b.Compose, b.Preset} {
		if w != "" {
			ways++
		}
	}
	if ways > 1 {
		k.add("app.build", "set one of dockerfile, compose or preset")
	}
	if b.Service != "" && b.Compose == "" {
		k.add("app.build.service", "only applies with compose")
	}
	if b.Preset != "" && !slices.Contains(Presets, b.Preset) {
		k.add("app.build.preset", "%q is not one of %s", b.Preset, strings.Join(Presets, ", "))
	}
	k.relPath("app.build.dockerfile", b.Dockerfile)
	k.relPath("app.build.compose", b.Compose)
}

func (k *checker) services(svcs map[string]Service) {
	for name, s := range svcs {
		if !slices.Contains(ServiceKind, name) {
			k.add("services."+name, "is not a known service (%s)", strings.Join(ServiceKind, ", "))
		}
		if s.Version != "" && !versionRe.MatchString(s.Version) {
			k.add("services."+name+".version", "%q is not a version such as 16 or 8.0", s.Version)
		}
	}
}

func (k *checker) users(users []User) {
	seen := map[string]bool{}
	for i, u := range users {
		field := fmt.Sprintf("users[%d]", i)
		if !roleRe.MatchString(u.Role) {
			k.add(field+".role", "%q: use lowercase letters, digits, - and _", u.Role)
		}
		if !emailRe.MatchString(u.Email) {
			k.add(field+".email", "%q is not an email address", u.Email)
		}
		if seen[strings.ToLower(u.Email)] {
			k.add(field+".email", "%s is listed twice", u.Email)
		}
		seen[strings.ToLower(u.Email)] = true
		if u.PasswordSecret == "" {
			k.add(field+".password_secret", "is required: name the secret that holds the password")
		} else {
			k.secret(field+".password_secret", u.PasswordSecret)
		}
	}
}

func (k *checker) auth(a Auth) {
	k.urlPath("auth.login_url", a.LoginURL)
	if a.TOTPSecret != "" {
		k.secret("auth.totp_secret", a.TOTPSecret)
	}
}

func (k *checker) suites(suites []Suite) {
	names := map[string]bool{}
	for i, s := range suites {
		field := fmt.Sprintf("tests[%d]", i)
		if strings.TrimSpace(s.Name) == "" || names[s.Name] {
			k.add(field+".name", "needs a unique name")
		}
		names[s.Name] = true
		if strings.TrimSpace(s.Run) == "" {
			k.add(field+".run", "is required")
		}
		switch {
		case s.Report.Format == "" && s.Report.Path != "":
			k.add(field+".report.format", "is required with a path (%s)", strings.Join(ReportKinds, ", "))
		case s.Report.Format != "" && !slices.Contains(ReportKinds, s.Report.Format):
			k.add(field+".report.format", "%q is not one of %s", s.Report.Format, strings.Join(ReportKinds, ", "))
		case s.Report.Format != "" && s.Report.Path == "":
			k.add(field+".report.path", "is required with a format")
		}
		k.relPath(field+".report.path", s.Report.Path)
		if t := time.Duration(s.Timeout); t < 0 || t > sandbox.MaxTTL {
			k.add(field+".timeout", "%s is outside 0 to %s", t, sandbox.MaxTTL)
		}
	}
}

func (k *checker) flows(f Flows) {
	if f.Explore.MaxFlows < 0 || f.Explore.MaxFlows > MaxExploreFlows {
		k.add("flows.explore.max_flows", "%d is outside 0 to %d", f.Explore.MaxFlows, MaxExploreFlows)
	}
	for i, p := range f.Explore.IgnorePaths {
		k.urlPath(fmt.Sprintf("flows.explore.ignore_paths[%d]", i), p)
	}
	for i, s := range f.Smoke {
		if strings.TrimSpace(s) == "" {
			k.add(fmt.Sprintf("flows.smoke[%d]", i), "is empty")
		}
	}
}

func (k *checker) security(s Security) {
	if s.Dynamic != "" && !slices.Contains(DynamicScan, s.Dynamic) {
		k.add("security.dynamic", "%q is not one of %s", s.Dynamic, strings.Join(DynamicScan, ", "))
	}
	if s.FailOn != "" && !slices.Contains(Severities, s.FailOn) {
		k.add("security.fail_on", "%q is not one of %s", s.FailOn, strings.Join(Severities, ", "))
	}
}

func (k *checker) secret(field, name string) {
	if !ValidSecretName(name) {
		k.add(field, "%q is not a secret name (uppercase letters, digits and _)", name)
	}
}

// relPath checks a path inside the repository.
func (k *checker) relPath(field, p string) {
	if p == "" {
		return
	}
	if path.IsAbs(p) || !filepath.IsLocal(filepath.FromSlash(p)) || strings.Contains(p, "\\") {
		k.add(field, "%q must be a relative path inside the repository", p)
	}
}

// urlPath checks a URL path on the app.
func (k *checker) urlPath(field, p string) {
	if p != "" && (!strings.HasPrefix(p, "/") || strings.HasPrefix(p, "//")) {
		k.add(field, "%q must be a path starting with /", p)
	}
}
