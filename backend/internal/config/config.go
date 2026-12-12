// Package config loads the control plane's configuration from the environment.
// It is read once at startup into a typed struct and validated, so the rest of
// the code never touches environment variables directly.
package config

import (
	"errors"
	"fmt"
	"log/slog"
	"strings"
)

// Environment names a deployment environment.
type Environment string

// Supported environments.
const (
	EnvLocal      Environment = "local"
	EnvStaging    Environment = "staging"
	EnvProduction Environment = "production"
)

// Config is the typed configuration shared by the API and the worker.
type Config struct {
	// Env is the deployment environment; it changes defaults such as log format.
	Env Environment
	// HTTPAddr is the listen address of the API server, e.g. ":8080".
	HTTPAddr string
	// LogLevel is the minimum level written to the log.
	LogLevel slog.Level
}

// ErrInvalid is wrapped by every validation error returned from Load.
var ErrInvalid = errors.New("invalid configuration")

// Load reads configuration through getenv (normally os.Getenv) and validates it.
// Unset variables take local-development defaults.
func Load(getenv func(string) string) (Config, error) {
	cfg := Config{
		Env:      Environment(withDefault(getenv("AUGUST_ENV"), string(EnvLocal))),
		HTTPAddr: withDefault(getenv("AUGUST_HTTP_ADDR"), ":8080"),
	}

	switch cfg.Env {
	case EnvLocal, EnvStaging, EnvProduction:
	default:
		return Config{}, fmt.Errorf("%w: AUGUST_ENV=%q (want local, staging or production)", ErrInvalid, cfg.Env)
	}

	if err := cfg.LogLevel.UnmarshalText([]byte(withDefault(getenv("AUGUST_LOG_LEVEL"), "info"))); err != nil {
		return Config{}, fmt.Errorf("%w: AUGUST_LOG_LEVEL: %w", ErrInvalid, err)
	}

	return cfg, nil
}

// withDefault returns v trimmed, or def when v is empty.
func withDefault(v, def string) string {
	if v = strings.TrimSpace(v); v != "" {
		return v
	}
	return def
}
