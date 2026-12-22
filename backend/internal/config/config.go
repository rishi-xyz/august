// Package config loads the control plane's configuration from the environment.
// It is read once at startup into a typed struct and validated, so the rest of
// the code never touches environment variables directly.
package config

import (
	"crypto/rsa"
	"crypto/x509"
	"encoding/base64"
	"encoding/pem"
	"errors"
	"fmt"
	"log/slog"
	"net/netip"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/shopspring/decimal"

	"github.com/august-dev/august/runner/llm"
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
	// GitHub is the GitHub App (sign-in and repositories); nil disables both.
	GitHub *GitHub
	// OTLPEndpoint is the base URL of an OTLP/HTTP collector, e.g.
	// "http://127.0.0.1:4318". Empty disables trace export (traces are still
	// created, so logs keep their trace IDs). Read from the standard
	// OTEL_EXPORTER_OTLP_ENDPOINT; other OTEL_* variables are read by the SDK.
	OTLPEndpoint string
	// S3 is the object storage for artifacts.
	S3 S3
	// TrustedProxies are the load balancers and proxies whose
	// X-Forwarded-For the API believes, for client IPs (rate limits, session
	// records). Empty means the direct peer is the client.
	TrustedProxies []netip.Prefix
	// RunTimeout is how long a run may work (booting or testing) before the
	// reaper times it out; it matches the sandbox TTL
	// (.docs/03-architecture/sandbox.md). AUGUST_RUN_TIMEOUT, e.g. "30m".
	RunTimeout time.Duration
	// SecretsKey (required, 32 bytes) wraps the keys that encrypt customers'
	// secrets (internal/secrets). AUGUST_SECRETS_KEY, base64.
	SecretsKey []byte
	// LLM is the gateway the cloud agent calls (.docs/03-architecture/test-agent.md#llm-gateway).
	LLM LLM
	// Launcher starts cloud runs; nil means none is configured.
	Launcher *Launcher
}

// LLM configures the LLM gateway.
type LLM struct {
	// AnthropicAPIKey is the provider key the gateway holds; "" turns the
	// gateway off (it answers 503). AUGUST_ANTHROPIC_API_KEY.
	AnthropicAPIKey string
	// AnthropicBaseURL overrides the API's address (tests, a proxy); nil
	// means Anthropic's own. AUGUST_ANTHROPIC_BASE_URL.
	AnthropicBaseURL *url.URL
	// RunBudgetUSD is what one run may spend on model calls.
	// AUGUST_LLM_RUN_BUDGET_USD, default 5.
	RunBudgetUSD decimal.Decimal
}

// GitHub configures the GitHub App. Its client ID and secret sign users in
// ("Continue with GitHub") and prove who installed the App; App enables
// connecting repositories. An OAuth app's credentials work for sign-in only.
type GitHub struct {
	ClientID     string
	ClientSecret string
	// App is nil when only sign-in is configured.
	App *GitHubApp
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

	var err error
	if cfg.RunTimeout, err = time.ParseDuration(withDefault(getenv("AUGUST_RUN_TIMEOUT"), "30m")); err != nil || cfg.RunTimeout < time.Minute {
		return Config{}, fmt.Errorf("%w: AUGUST_RUN_TIMEOUT must be a duration of at least 1m, e.g. 30m", ErrInvalid)
	}

	if cfg.TrustedProxies, err = parsePrefixes(getenv("AUGUST_TRUSTED_PROXIES")); err != nil {
		return Config{}, fmt.Errorf("%w: AUGUST_TRUSTED_PROXIES: %w", ErrInvalid, err)
	}
	if cfg.S3, err = loadS3(getenv); err != nil {
		return Config{}, err
	}
	if cfg.SecretsKey, err = loadSecretsKey(getenv); err != nil {
		return Config{}, err
	}
	if cfg.LLM, err = loadLLM(getenv); err != nil {
		return Config{}, err
	}
	if cfg.Launcher, err = loadLauncher(cfg.Env, getenv); err != nil {
		return Config{}, err
	}
	if err := loadWeb(&cfg, getenv); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

// loadSecretsKey reads the key that wraps customers' keys. The error never
// quotes the value: it may be a mistyped key.
func loadSecretsKey(getenv func(string) string) ([]byte, error) {
	k, err := base64.StdEncoding.DecodeString(strings.TrimSpace(getenv("AUGUST_SECRETS_KEY")))
	if err != nil || len(k) != 32 {
		return nil, fmt.Errorf("%w: AUGUST_SECRETS_KEY is required as 32 bytes in base64 (openssl rand -base64 32; locally, copy it from .env.example)", ErrInvalid)
	}
	return k, nil
}

// loadWeb reads the settings for users and browsers: public URL, mail and GitHub.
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
		for _, k := range gitHubAppVars {
			if strings.TrimSpace(getenv(k)) != "" {
				return fmt.Errorf("%w: %s needs AUGUST_GITHUB_CLIENT_ID and AUGUST_GITHUB_CLIENT_SECRET (the App's own)", ErrInvalid, k)
			}
		}
		return nil
	}
	gh := &GitHub{ClientID: id, ClientSecret: secret}
	if gh.WebURL, err = parseHTTPURL(withDefault(getenv("AUGUST_GITHUB_URL"), "https://github.com")); err != nil {
		return fmt.Errorf("%w: AUGUST_GITHUB_URL: %w", ErrInvalid, err)
	}
	if gh.APIURL, err = parseHTTPURL(withDefault(getenv("AUGUST_GITHUB_API_URL"), "https://api.github.com")); err != nil {
		return fmt.Errorf("%w: AUGUST_GITHUB_API_URL: %w", ErrInvalid, err)
	}
	if gh.App, err = loadGitHubApp(getenv); err != nil {
		return err
	}
	cfg.GitHub = gh
	return nil
}

// S3 configures S3-compatible object storage (SeaweedFS locally).
type S3 struct {
	// Endpoint is the S3 API URL the API calls; nil uses AWS for Region.
	Endpoint *url.URL
	// PublicEndpoint is the host presigned URLs point at, for browsers and
	// runners, when they reach storage by another name; nil means Endpoint.
	PublicEndpoint *url.URL
	Region         string
	Bucket         string
	// AccessKey and SecretKey; both empty uses the default AWS credential
	// chain (e.g. a workload's IAM role).
	AccessKey string
	SecretKey string
}

// loadLLM reads the LLM gateway's settings.
func loadLLM(getenv func(string) string) (LLM, error) {
	l := LLM{AnthropicAPIKey: strings.TrimSpace(getenv("AUGUST_ANTHROPIC_API_KEY"))}
	if v := strings.TrimSpace(getenv("AUGUST_ANTHROPIC_BASE_URL")); v != "" {
		u, err := parseHTTPURL(v)
		if err != nil {
			return LLM{}, fmt.Errorf("%w: AUGUST_ANTHROPIC_BASE_URL: %w", ErrInvalid, err)
		}
		l.AnthropicBaseURL = u
	}
	b, err := decimal.NewFromString(withDefault(getenv("AUGUST_LLM_RUN_BUDGET_USD"), llm.DefaultRunBudgetUSD))
	if err != nil || !b.IsPositive() {
		return LLM{}, fmt.Errorf("%w: AUGUST_LLM_RUN_BUDGET_USD must be a positive amount, e.g. 5 or 2.50", ErrInvalid)
	}
	l.RunBudgetUSD = b
	return l, nil
}

// loadS3 reads the AUGUST_S3_* settings.
func loadS3(getenv func(string) string) (S3, error) {
	s := S3{
		Region:    withDefault(getenv("AUGUST_S3_REGION"), "us-east-1"),
		Bucket:    strings.TrimSpace(getenv("AUGUST_S3_BUCKET")),
		AccessKey: strings.TrimSpace(getenv("AUGUST_S3_ACCESS_KEY")),
		SecretKey: strings.TrimSpace(getenv("AUGUST_S3_SECRET_KEY")),
	}
	if s.Bucket == "" {
		return S3{}, fmt.Errorf("%w: AUGUST_S3_BUCKET is required", ErrInvalid)
	}
	if (s.AccessKey == "") != (s.SecretKey == "") {
		return S3{}, fmt.Errorf("%w: set both AUGUST_S3_ACCESS_KEY and AUGUST_S3_SECRET_KEY, or neither", ErrInvalid)
	}
	for name, dst := range map[string]**url.URL{"AUGUST_S3_ENDPOINT": &s.Endpoint, "AUGUST_S3_PUBLIC_ENDPOINT": &s.PublicEndpoint} {
		if v := strings.TrimSpace(getenv(name)); v != "" {
			u, err := parseHTTPURL(v)
			if err != nil {
				return S3{}, fmt.Errorf("%w: %s: %w", ErrInvalid, name, err)
			}
			*dst = u
		}
	}
	return s, nil
}

// GitHubApp holds what acting as the GitHub App needs.
type GitHubApp struct {
	// ID is the App ID from the App's settings page.
	ID int64
	// Slug is the App's URL name: github.com/apps/<slug>.
	Slug string
	// PrivateKey signs the App's JWTs. It is read from a file that the
	// secrets manager mounts (LR-000: never in the repo or the environment).
	PrivateKey *rsa.PrivateKey
	// WebhookSecret verifies X-Hub-Signature-256 on webhooks.
	WebhookSecret []byte
}

// gitHubAppVars must be set together.
var gitHubAppVars = []string{"AUGUST_GITHUB_APP_ID", "AUGUST_GITHUB_APP_SLUG", "AUGUST_GITHUB_APP_PRIVATE_KEY_FILE", "AUGUST_GITHUB_WEBHOOK_SECRET"}

// loadGitHubApp reads the App settings; it returns nil when none are set.
func loadGitHubApp(getenv func(string) string) (*GitHubApp, error) {
	v := map[string]string{}
	for _, k := range gitHubAppVars {
		if s := strings.TrimSpace(getenv(k)); s != "" {
			v[k] = s
		}
	}
	if len(v) == 0 {
		return nil, nil //nolint:nilnil // no App configured is a valid state
	}
	if len(v) != len(gitHubAppVars) {
		return nil, fmt.Errorf("%w: set all of %s, or none", ErrInvalid, strings.Join(gitHubAppVars, ", "))
	}
	id, err := strconv.ParseInt(v["AUGUST_GITHUB_APP_ID"], 10, 64)
	if err != nil || id <= 0 {
		return nil, fmt.Errorf("%w: AUGUST_GITHUB_APP_ID must be a positive integer", ErrInvalid)
	}
	key, err := readRSAKey(v["AUGUST_GITHUB_APP_PRIVATE_KEY_FILE"])
	if err != nil {
		return nil, fmt.Errorf("%w: AUGUST_GITHUB_APP_PRIVATE_KEY_FILE: %w", ErrInvalid, err)
	}
	return &GitHubApp{ID: id, Slug: v["AUGUST_GITHUB_APP_SLUG"], PrivateKey: key, WebhookSecret: []byte(v["AUGUST_GITHUB_WEBHOOK_SECRET"])}, nil
}

// readRSAKey reads a PEM RSA private key in PKCS #1 (as GitHub issues it) or PKCS #8 form.
func readRSAKey(path string) (*rsa.PrivateKey, error) {
	b, err := os.ReadFile(path) //nolint:gosec // the path comes from the operator's config
	if err != nil {
		return nil, fmt.Errorf("read key: %w", err)
	}
	block, _ := pem.Decode(b)
	if block == nil {
		return nil, errors.New("no PEM block")
	}
	if key, err := x509.ParsePKCS1PrivateKey(block.Bytes); err == nil {
		return key, nil
	}
	parsed, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		return nil, fmt.Errorf("parse key: %w", err)
	}
	key, ok := parsed.(*rsa.PrivateKey)
	if !ok {
		return nil, errors.New("not an RSA key")
	}
	return key, nil
}

// parseHTTPURL parses s, which must be an absolute http(s) URL with a host.
// parsePrefixes reads a comma-separated list of CIDR prefixes or single
// addresses (a /32 or /128).
func parsePrefixes(s string) ([]netip.Prefix, error) {
	var out []netip.Prefix
	for f := range strings.SplitSeq(s, ",") {
		f = strings.TrimSpace(f)
		if f == "" {
			continue
		}
		if a, err := netip.ParseAddr(f); err == nil {
			out = append(out, netip.PrefixFrom(a.Unmap(), a.Unmap().BitLen()))
			continue
		}
		p, err := netip.ParsePrefix(f)
		if err != nil {
			return nil, fmt.Errorf("%q is not an IP address or CIDR prefix", f)
		}
		out = append(out, p.Masked())
	}
	return out, nil
}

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
