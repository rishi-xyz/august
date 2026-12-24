// Package config is the `august.yml` file: how to build, boot and test a
// repository (.docs/03-architecture/config-spec.md). Every field is
// optional; detection fills in what the file leaves out. Secrets are named,
// never inlined.
package config

import (
	"fmt"
	"slices"
	"time"
)

// Version is the schema version this runner reads.
const Version = 1

// Config is a parsed `august.yml`.
type Config struct {
	Version  int                `yaml:"version"`
	App      App                `yaml:"app"`
	Services map[string]Service `yaml:"services"`
	// Setup commands run in order, each in a fresh container from the app
	// image, once services are healthy.
	Setup    []string `yaml:"setup"`
	Users    []User   `yaml:"users"`
	Auth     Auth     `yaml:"auth"`
	Tests    []Suite  `yaml:"tests"`
	Flows    Flows    `yaml:"flows"`
	Security Security `yaml:"security"`
	Network  Network  `yaml:"network"`
	Limits   Limits   `yaml:"limits"`
}

// App is how to build and start the application under test.
type App struct {
	Build Build `yaml:"build"`
	// Start overrides the image's command.
	Start  string            `yaml:"start"`
	Port   int               `yaml:"port"`
	Health Health            `yaml:"health"`
	Env    map[string]string `yaml:"env"`
	// Secrets names secrets stored in the dashboard, passed as env.
	Secrets []string `yaml:"secrets"`
}

// Build names one way to build the app image.
type Build struct {
	Dockerfile string `yaml:"dockerfile"`
	Compose    string `yaml:"compose"`
	// Service is the app's service in the compose file.
	Service string `yaml:"service"`
	// Preset is a stack image: node, python, ruby or go.
	Preset string `yaml:"preset"`
}

// Health is the app's readiness check: an HTTP 2xx on Path.
type Health struct {
	Path    string   `yaml:"path"`
	Timeout Duration `yaml:"timeout"`
}

// Service is a preset dependency; its key in services names the kind.
type Service struct {
	Version string `yaml:"version"`
}

// User is a test account for one role.
type User struct {
	Role  string `yaml:"role"`
	Email string `yaml:"email"`
	// PasswordSecret names the secret holding the password.
	PasswordSecret string `yaml:"password_secret"`
}

// Auth gives the agent hints for signing in.
type Auth struct {
	LoginURL string `yaml:"login_url"`
	// TOTPSecret names the secret holding a TOTP seed.
	TOTPSecret string `yaml:"totp_secret"`
}

// Suite is an existing test suite to run.
type Suite struct {
	Name string `yaml:"name"`
	// Run is the command, run through sh -c in a container from the app
	// image, with the app's environment.
	Run    string `yaml:"run"`
	Report Report `yaml:"report"`
	// Timeout bounds the command (default 15m).
	Timeout Duration `yaml:"timeout"`
}

// Report is where a suite writes its results.
type Report struct {
	// Format is junit (JUnit XML) or tap (TAP 13 or 14).
	Format string `yaml:"format"`
	// Path is relative to the directory the command runs in: the app
	// image's working directory.
	Path string `yaml:"path"`
}

// Flows configures the AI test agent.
type Flows struct {
	// Impact tests the flows a change touches (default true).
	Impact *bool    `yaml:"impact"`
	Smoke  []string `yaml:"smoke"`
	// Crawl tries every control the app shows.
	Crawl Switch `yaml:"crawl"`
	// API checks the backend with changed copies of what the pages asked of it.
	API           Switch   `yaml:"api"`
	Explore       Explore  `yaml:"explore"`
	MaskSelectors []string `yaml:"mask_selectors"`
}

// ImpactEnabled reports whether impact mode picks the flows a change
// touches; it does unless flows.impact is false.
func (f Flows) ImpactEnabled() bool { return f.Impact == nil || *f.Impact }

// Switch turns on a part of the flows phase that needs no model.
type Switch struct {
	// Enabled turns it on (default true).
	Enabled *bool `yaml:"enabled"`
}

// On reports whether it is on: always, unless enabled is false.
func (s Switch) On() bool { return s.Enabled == nil || *s.Enabled }

// Explore configures exploration beyond known flows.
type Explore struct {
	Enabled  *bool `yaml:"enabled"`
	MaxFlows int   `yaml:"max_flows"`
	// IgnorePaths are left alone, by the crawl too; ** matches anything.
	IgnorePaths []string `yaml:"ignore_paths"`
}

// DefaultExploreFlows is flows.explore.max_flows when it is not set.
const DefaultExploreFlows = 8

// On reports whether the agent explores for new flows; it does unless
// flows.explore.enabled is false.
func (e Explore) On() bool { return e.Enabled == nil || *e.Enabled }

// Flows is how many new flows one run may record.
func (e Explore) Flows() int {
	if e.MaxFlows == 0 {
		return DefaultExploreFlows
	}
	return e.MaxFlows
}

// Security configures the security phases.
type Security struct {
	// Static runs semgrep, osv-scanner and gitleaks (default true).
	Static *bool `yaml:"static"`
	// Dynamic is "off" or "passive" (ZAP baseline).
	Dynamic string `yaml:"dynamic"`
	// FailOn is the lowest new severity that fails the check.
	FailOn string `yaml:"fail_on"`
}

// DynamicOff turns the dynamic scan off (security.dynamic).
const DynamicOff = "off"

// StaticEnabled reports whether the static scans run; they do unless
// security.static is false.
func (s Security) StaticEnabled() bool { return s.Static == nil || *s.Static }

// DynamicEnabled reports whether ZAP's passive scan runs; it does unless
// security.dynamic is off.
func (s Security) DynamicEnabled() bool { return s.Dynamic != DynamicOff }

// Network is the runtime egress allowlist.
type Network struct {
	Allow []string `yaml:"allow"`
}

// Limits bounds the run.
type Limits struct {
	Timeout Duration `yaml:"timeout"`
}

// Duration is a time.Duration written in Go syntax ("90s", "15m").
type Duration time.Duration

// UnmarshalText parses Go duration syntax.
func (d *Duration) UnmarshalText(b []byte) error {
	v, err := time.ParseDuration(string(b))
	if err != nil {
		return fmt.Errorf("%q is not a duration such as 90s or 15m", b)
	}
	*d = Duration(v)
	return nil
}

// MarshalText writes Go duration syntax; zero, which means unset, is empty.
func (d Duration) MarshalText() ([]byte, error) {
	if d == 0 {
		return nil, nil
	}
	return []byte(time.Duration(d).String()), nil
}

// SecretNames lists the secrets the config names (app.secrets,
// users[].password_secret, auth.totp_secret), each once, sorted: the only
// values a run looks up.
func (c Config) SecretNames() []string {
	names := slices.Clone(c.App.Secrets)
	for _, u := range c.Users {
		names = append(names, u.PasswordSecret)
	}
	if c.Auth.TOTPSecret != "" {
		names = append(names, c.Auth.TOTPSecret)
	}
	names = slices.DeleteFunc(names, func(n string) bool { return n == "" })
	slices.Sort(names)
	return slices.Compact(names)
}
