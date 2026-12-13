// Package config loads the control plane's configuration from the environment.
// It is read once at startup into a typed struct and validated, so the rest of
// the code never touches environment variables directly.
package config

import (
	"errors"
	"fmt"
	"log/slog"
	"net/url"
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
	// OpsAddr is the listen address of the internal ops server (/livez, /readyz,
	// /metrics). It defaults to loopback; deployments expose it to the cluster only.
	OpsAddr string
	// LogLevel is the minimum level written to the log.
	LogLevel slog.Level
	// DatabaseURL is the Postgres connection URL (required), e.g.
	// "postgres://user:pass@127.0.0.1:5432/august?sslmode=disable".
	DatabaseURL string
	// OTLPEndpoint is the base URL of an OTLP/HTTP collector, e.g.
	// "http://127.0.0.1:4318". Empty disables trace export (traces are still
	// created, so logs keep their trace IDs). Read from the standard
	// OTEL_EXPORTER_OTLP_ENDPOINT; other OTEL_* variables are read by the SDK.
	OTLPEndpoint string
}

// ErrInvalid is wrapped by every validation error returned from Load.
var ErrInvalid = errors.New("invalid configuration")

// Load reads configuration through getenv (normally os.Getenv) and validates it.
// Unset variables take local-development defaults.
func Load(getenv func(string) string) (Config, error) {
	cfg := Config{
		Env:          Environment(withDefault(getenv("AUGUST_ENV"), string(EnvLocal))),
		HTTPAddr:     withDefault(getenv("AUGUST_HTTP_ADDR"), ":8080"),
		OpsAddr:      withDefault(getenv("AUGUST_OPS_ADDR"), "127.0.0.1:9091"),
		DatabaseURL:  strings.TrimSpace(getenv("AUGUST_DATABASE_URL")),
		OTLPEndpoint: strings.TrimSpace(getenv("OTEL_EXPORTER_OTLP_ENDPOINT")),
	}

	if cfg.DatabaseURL == "" {
		return Config{}, fmt.Errorf("%w: AUGUST_DATABASE_URL is required (locally: set -a; . ./.env; set +a)", ErrInvalid)
	}

	switch cfg.Env {
	case EnvLocal, EnvStaging, EnvProduction:
	default:
		return Config{}, fmt.Errorf("%w: AUGUST_ENV=%q (want local, staging or production)", ErrInvalid, cfg.Env)
	}

	if err := cfg.LogLevel.UnmarshalText([]byte(withDefault(getenv("AUGUST_LOG_LEVEL"), "info"))); err != nil {
		return Config{}, fmt.Errorf("%w: AUGUST_LOG_LEVEL: %w", ErrInvalid, err)
	}

	if cfg.OTLPEndpoint != "" {
		if err := validateHTTPURL(cfg.OTLPEndpoint); err != nil {
			return Config{}, fmt.Errorf("%w: OTEL_EXPORTER_OTLP_ENDPOINT: %w", ErrInvalid, err)
		}
	}

	return cfg, nil
}

// validateHTTPURL reports whether s is an absolute http(s) URL with a host.
func validateHTTPURL(s string) error {
	u, err := url.Parse(s)
	if err != nil {
		return fmt.Errorf("parse %q: %w", s, err)
	}
	if (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return fmt.Errorf("%q is not an absolute http(s) URL", s)
	}
	return nil
}

// withDefault returns v trimmed, or def when v is empty.
func withDefault(v, def string) string {
	if v = strings.TrimSpace(v); v != "" {
		return v
	}
	return def
}
