package detect

import (
	"strings"

	"github.com/august-dev/august/runner/config"
)

// Resolve merges what was detected with the repository's august.yml (file,
// nil when there is none) and the defaults, and returns the config the run
// uses with the reasons for each detected or default value. A value the
// file sets wins; a section the file sets replaces the detected one.
func Resolve(detected Result, file *config.Config) (config.Config, []Reason) {
	c := detected.Config
	reasons := detected.Reasons
	if file != nil {
		c = overlay(c, *file)
		reasons = keep(reasons, *file)
	}
	defaults := []struct {
		field, value string
		apply        func() bool
	}{
		{"app.health.path", DefaultHealthPath, func() bool {
			if c.App.Health.Path != "" {
				return false
			}
			c.App.Health.Path = DefaultHealthPath
			return true
		}},
		{"app.health.timeout", DefaultHealthTimeout.String(), func() bool {
			if c.App.Health.Timeout != 0 {
				return false
			}
			c.App.Health.Timeout = config.Duration(DefaultHealthTimeout)
			return true
		}},
		{"limits.timeout", DefaultRunTimeout.String(), func() bool {
			if c.Limits.Timeout != 0 {
				return false
			}
			c.Limits.Timeout = config.Duration(DefaultRunTimeout)
			return true
		}},
	}
	for _, d := range defaults {
		if d.apply() {
			reasons = append(reasons, Reason{Field: d.field, Value: d.value, Evidence: "default"})
		}
	}
	return c, reasons
}

// overlay applies the file's values over the detected ones.
func overlay(c, f config.Config) config.Config {
	c.Version = f.Version
	b := f.App.Build
	if b.Dockerfile != "" || b.Compose != "" || b.Preset != "" {
		c.App.Build = b
	}
	if f.App.Start != "" {
		c.App.Start = f.App.Start
	}
	if f.App.Port != 0 {
		c.App.Port = f.App.Port
	}
	if f.App.Health.Path != "" {
		c.App.Health.Path = f.App.Health.Path
	}
	if f.App.Health.Timeout != 0 {
		c.App.Health.Timeout = f.App.Health.Timeout
	}
	for k, v := range f.App.Env {
		if c.App.Env == nil {
			c.App.Env = map[string]string{}
		}
		c.App.Env[k] = v
	}
	c.App.Secrets = f.App.Secrets
	if f.Services != nil {
		c.Services = f.Services
	}
	if f.Setup != nil {
		c.Setup = f.Setup
	}
	c.Users, c.Auth, c.Tests, c.Flows, c.Security, c.Network = f.Users, f.Auth, f.Tests, f.Flows, f.Security, f.Network
	if f.Limits.Timeout != 0 {
		c.Limits.Timeout = f.Limits.Timeout
	}
	return c
}

// keep drops the reasons for values the file overrode.
func keep(reasons []Reason, f config.Config) []Reason {
	b := f.App.Build
	overridden := map[string]bool{
		"app.build.preset":     b.Dockerfile != "" || b.Compose != "" || b.Preset != "",
		"app.build.dockerfile": b.Dockerfile != "" || b.Compose != "" || b.Preset != "",
		"app.build.compose":    b.Dockerfile != "" || b.Compose != "" || b.Preset != "",
		"app.start":            f.App.Start != "",
		"app.port":             f.App.Port != 0,
		"setup":                f.Setup != nil,
	}
	out := reasons[:0:0]
	for _, r := range reasons {
		if overridden[r.Field] || (f.Services != nil && strings.HasPrefix(r.Field, "services.")) {
			continue
		}
		out = append(out, r)
	}
	return out
}
