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
	// PublicURL is the dashboard origin users see, e.g. "https://app.example.com".
	// Sign-in links and OAuth redirects point here, and browser requests must
	// come from this origin.
	PublicURL *url.URL
	// SMTPURL is the mail server (required), e.g. "smtp://127.0.0.1:1025" or
	// "smtps://user:pass@smtp.example.com:465".
	SMTPURL *url.URL
	// MailFrom is the From address of every email.
	MailFrom string
	// GitHubOAuth is the GitHub sign-in app; nil disables "Continue with GitHub".
	GitHubOAuth *GitHubOAuth
	// OTLPEndpoint is the base URL of an OTLP/HTTP collector, e.g.
	// "http://127.0.0.1:4318". Empty disables trace export (traces are still
	// created, so logs keep their trace IDs). Read from the standard
	// OTEL_EXPORTER_OTLP_ENDPOINT; other OTEL_* variables are read by the SDK.
	OTLPEndpoint string
}

// GitHubOAuth configures sign-in with GitHub.
type GitHubOAuth struct {
	ClientID     string
	ClientSecret string
	// WebURL and APIURL default to github.com; tests and GitHub Enterprise override them.
	WebURL *url.URL
	APIURL *url.URL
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
		if _, err := parseHTTPURL(cfg.OTLPEndpoint); err != nil {
			return Config{}, fmt.Errorf("%w: OTEL_EXPORTER_OTLP_ENDPOINT: %w", ErrInvalid, err)
		}
	}

	if err := loadWeb(&cfg, getenv); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

// loadWeb reads the settings for users and browsers: public URL, mail and GitHub sign-in.
func loadWeb(cfg *Config, getenv func(string) string) error {
	var err error
	if cfg.PublicURL, err = parseHTTPURL(withDefault(getenv("AUGUST_PUBLIC_URL"), "http://localhost:3000")); err != nil {
		return fmt.Errorf("%w: AUGUST_PUBLIC_URL: %w", ErrInvalid, err)
	}
	if cfg.PublicURL.Path != "" && cfg.PublicURL.Path != "/" {
		return fmt.Errorf("%w: AUGUST_PUBLIC_URL must be an origin without a path", ErrInvalid)
	}
	cfg.PublicURL.Path = ""

	smtpURL := strings.TrimSpace(getenv("AUGUST_SMTP_URL"))
	if cfg.SMTPURL, err = url.Parse(smtpURL); err != nil || (cfg.SMTPURL.Scheme != "smtp" && cfg.SMTPURL.Scheme != "smtps") || cfg.SMTPURL.Host == "" {
		return fmt.Errorf("%w: AUGUST_SMTP_URL is required as smtp://host:port or smtps://user:pass@host:port", ErrInvalid)
	}
	cfg.MailFrom = withDefault(getenv("AUGUST_MAIL_FROM"), "August <noreply@localhost>")

	id, secret := strings.TrimSpace(getenv("AUGUST_GITHUB_CLIENT_ID")), strings.TrimSpace(getenv("AUGUST_GITHUB_CLIENT_SECRET"))
	if (id == "") != (secret == "") {
		return fmt.Errorf("%w: set both AUGUST_GITHUB_CLIENT_ID and AUGUST_GITHUB_CLIENT_SECRET, or neither", ErrInvalid)
	}
	if id == "" {
		return nil
	}
	gh := &GitHubOAuth{ClientID: id, ClientSecret: secret}
	if gh.WebURL, err = parseHTTPURL(withDefault(getenv("AUGUST_GITHUB_URL"), "https://github.com")); err != nil {
		return fmt.Errorf("%w: AUGUST_GITHUB_URL: %w", ErrInvalid, err)
	}
	if gh.APIURL, err = parseHTTPURL(withDefault(getenv("AUGUST_GITHUB_API_URL"), "https://api.github.com")); err != nil {
		return fmt.Errorf("%w: AUGUST_GITHUB_API_URL: %w", ErrInvalid, err)
	}
	cfg.GitHubOAuth = gh
	return nil
}

// parseHTTPURL parses s, which must be an absolute http(s) URL with a host.
func parseHTTPURL(s string) (*url.URL, error) {
	u, err := url.Parse(s)
	if err != nil {
		return nil, fmt.Errorf("parse %q: %w", s, err)
	}
	if (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, fmt.Errorf("%q is not an absolute http(s) URL", s)
	}
	return u, nil
}

// withDefault returns v trimmed, or def when v is empty.
func withDefault(v, def string) string {
	if v = strings.TrimSpace(v); v != "" {
		return v
	}
	return def
}
