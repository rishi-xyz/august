package config

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"log/slog"
	"maps"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/shopspring/decimal"

	"github.com/august-dev/august/runner/llm"
)

const (
	dbURL      = "postgres://u:p@127.0.0.1:5432/august"
	smtpURL    = "smtp://127.0.0.1:1025"
	defaultOps = "127.0.0.1:9091"
	// secretsKey is 32 zero bytes.
	secretsKey = "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA="
)

// envMap serves m on top of the required variables; a key set to "" in m unsets it.
func envMap(m map[string]string) func(string) string {
	return func(k string) string {
		if v, ok := m[k]; ok {
			return v
		}
		return map[string]string{"AUGUST_DATABASE_URL": dbURL, "AUGUST_SMTP_URL": smtpURL, "AUGUST_S3_BUCKET": "artifacts", "AUGUST_SECRETS_KEY": secretsKey}[k]
	}
}

func mustURL(s string) *url.URL {
	u, err := url.Parse(s)
	if err != nil {
		panic(err)
	}
	return u
}

func mustProvider(s llm.Settings) *llm.Provider {
	p, err := llm.NewProvider(s)
	if err != nil {
		panic(err)
	}
	return p
}

// defaults is the configuration with nothing but the required variables set.
func defaults() Config {
	return Config{
		Env: EnvLocal, HTTPAddr: ":8080", OpsAddr: defaultOps, LogLevel: slog.LevelInfo, DatabaseURL: dbURL,
		PublicURL: mustURL("http://localhost:3000"), SMTPURL: mustURL(smtpURL), MailFrom: "August <noreply@localhost>",
		RunTimeout: 30 * time.Minute, S3: S3{Region: "us-east-1", Bucket: "artifacts"},
		LLM: LLM{AllowPrivate: true, RunBudgetUSD: decimal.RequireFromString("5")}, SecretsKey: make([]byte, 32),
	}
}

func TestLoad(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		env  map[string]string
		edit func(*Config)
	}{
		{name: "defaults", edit: func(*Config) {}},
		{
			name: "explicit values",
			env: map[string]string{
				"AUGUST_ENV": "production", "AUGUST_HTTP_ADDR": ":9000", "AUGUST_OPS_ADDR": ":9100",
				"AUGUST_LOG_LEVEL": "debug", "OTEL_EXPORTER_OTLP_ENDPOINT": "https://otel.example:4318",
				"AUGUST_PUBLIC_URL": "https://app.example.com/", "AUGUST_MAIL_FROM": "A <a@example.com>",
				"AUGUST_RUN_TIMEOUT": "45m", llm.EnvKey: " sk-test ", llm.EnvBaseURL: "http://127.0.0.1:9999",
				"AUGUST_LLM_RUN_BUDGET_USD": "2.50",
			},
			edit: func(c *Config) {
				c.LLM = LLM{Provider: mustProvider(llm.Settings{Key: "sk-test", BaseURL: "http://127.0.0.1:9999"}), RunBudgetUSD: decimal.RequireFromString("2.50")}
				c.Env, c.HTTPAddr, c.OpsAddr, c.LogLevel, c.RunTimeout = EnvProduction, ":9000", ":9100", slog.LevelDebug, 45*time.Minute
				c.OTLPEndpoint, c.PublicURL, c.MailFrom = "https://otel.example:4318", mustURL("https://app.example.com"), "A <a@example.com>"
			},
		},
		{
			name: "trusted proxies",
			env:  map[string]string{"AUGUST_TRUSTED_PROXIES": " 10.0.0.0/8, 192.168.1.7 ,fd00::/8,10.1.2.3/8"},
			edit: func(c *Config) {
				c.TrustedProxies = []netip.Prefix{
					netip.MustParsePrefix("10.0.0.0/8"), netip.MustParsePrefix("192.168.1.7/32"),
					netip.MustParsePrefix("fd00::/8"), netip.MustParsePrefix("10.0.0.0/8"),
				}
			},
		},
		{
			name: "whitespace is trimmed",
			env:  map[string]string{"AUGUST_ENV": "  staging  ", "OTEL_EXPORTER_OTLP_ENDPOINT": " http://c:4318 "},
			edit: func(c *Config) { c.Env, c.OTLPEndpoint, c.LLM.AllowPrivate = EnvStaging, "http://c:4318", false },
		},
		{
			name: "s3 with endpoints and keys",
			env: map[string]string{
				"AUGUST_S3_ENDPOINT": "http://seaweedfs:8333", "AUGUST_S3_PUBLIC_ENDPOINT": "https://files.example.com",
				"AUGUST_S3_REGION": "eu-west-1", "AUGUST_S3_ACCESS_KEY": "ak", "AUGUST_S3_SECRET_KEY": "sk",
			},
			edit: func(c *Config) {
				c.S3 = S3{
					Endpoint: mustURL("http://seaweedfs:8333"), PublicEndpoint: mustURL("https://files.example.com"),
					Region: "eu-west-1", Bucket: "artifacts", AccessKey: "ak", SecretKey: "sk",
				}
			},
		},
		{
			name: "docker launcher, local",
			env: map[string]string{
				"AUGUST_LAUNCHER": "docker", "AUGUST_JOB_IMAGE": "j:dev", "AUGUST_RUNNER_IMAGE": "r:dev", "AUGUST_AGENT_IMAGE": "a:dev",
				"AUGUST_JOB_API_URL": "http://localhost:8080/", "AUGUST_JOB_NETWORK": "host", "AUGUST_DEV_GATEWAY": "host.docker.internal:8080",
			},
			edit: func(c *Config) {
				c.Launcher = &Launcher{
					JobImage: "j:dev", RunnerImage: "r:dev", AgentImage: "a:dev", APIURL: "http://localhost:8080",
					Network: "host", DevGateway: "host.docker.internal:8080",
				}
			},
		},
		{
			name: "github sign-in with default URLs",
			env:  map[string]string{"AUGUST_GITHUB_CLIENT_ID": "id", "AUGUST_GITHUB_CLIENT_SECRET": "secret"},
			edit: func(c *Config) {
				c.GitHub = &GitHub{
					ClientID: "id", ClientSecret: "secret",
					WebURL: mustURL("https://github.com"), APIURL: mustURL("https://api.github.com"),
				}
			},
		},
	}
	keyFile, key := writeKey(t)
	tests = append(tests, struct {
		name string
		env  map[string]string
		edit func(*Config)
	}{
		name: "github app",
		env: map[string]string{
			"AUGUST_GITHUB_CLIENT_ID": "id", "AUGUST_GITHUB_CLIENT_SECRET": "secret",
			"AUGUST_GITHUB_APP_ID": "42", "AUGUST_GITHUB_APP_SLUG": "august-dev",
			"AUGUST_GITHUB_APP_PRIVATE_KEY_FILE": keyFile, "AUGUST_GITHUB_WEBHOOK_SECRET": "whsec",
		},
		edit: func(c *Config) {
			c.GitHub = &GitHub{
				ClientID: "id", ClientSecret: "secret",
				WebURL: mustURL("https://github.com"), APIURL: mustURL("https://api.github.com"),
				App: &GitHubApp{ID: 42, Slug: "august-dev", PrivateKey: key, WebhookSecret: []byte("whsec")},
			}
		},
	})
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := Load(envMap(tt.env))
			if err != nil {
				t.Fatalf("Load() unexpected error: %v", err)
			}
			want := defaults()
			tt.edit(&want)
			if gotKey, wantKey := takeKey(&got), takeKey(&want); (gotKey == nil) != (wantKey == nil) || (gotKey != nil && !gotKey.Equal(wantKey)) {
				t.Errorf("Load() App private key differs from the one written")
			}
			if !reflect.DeepEqual(got, want) {
				t.Errorf("Load() =\n%+v\nwant\n%+v", got, want)
			}
		})
	}
}

// takeKey removes the GitHub App private key from c and returns it (nil if
// none). Keys are compared with Equal, never reflect.DeepEqual: a parsed key's
// unexported precomputed values (dP, dQ) can drop a leading zero byte that
// the generated key keeps, so equal keys are not always deeply equal.
func takeKey(c *Config) *rsa.PrivateKey {
	if c.GitHub == nil || c.GitHub.App == nil {
		return nil
	}
	key := c.GitHub.App.PrivateKey
	c.GitHub.App.PrivateKey = nil
	return key
}

// writeKey writes a fresh RSA key as PKCS #1 PEM, the form GitHub issues.
func writeKey(t *testing.T) (string, *rsa.PrivateKey) {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "app.pem")
	if err := os.WriteFile(path, pem.EncodeToMemory(&pem.Block{Type: "RSA " + "PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(key)}), 0o600); err != nil {
		t.Fatal(err)
	}
	return path, key
}

func TestLoadInvalid(t *testing.T) {
	t.Parallel()
	app := func(extra map[string]string) map[string]string {
		m := map[string]string{
			"AUGUST_GITHUB_CLIENT_ID": "id", "AUGUST_GITHUB_CLIENT_SECRET": "s", "AUGUST_GITHUB_APP_ID": "1",
			"AUGUST_GITHUB_APP_SLUG": "a", "AUGUST_GITHUB_APP_PRIVATE_KEY_FILE": "/nonexistent", "AUGUST_GITHUB_WEBHOOK_SECRET": "w",
		}
		maps.Copy(m, extra)
		return m
	}
	notPEM := filepath.Join(t.TempDir(), "x.pem")
	if err := os.WriteFile(notPEM, []byte("not a key"), 0o600); err != nil {
		t.Fatal(err)
	}
	keyFile, _ := writeKey(t)
	// launcher is a valid docker launcher with extra laid over it; nil
	// extra leaves out the images.
	launcher := func(extra map[string]string) map[string]string {
		m := map[string]string{"AUGUST_LAUNCHER": "docker", "AUGUST_JOB_API_URL": "https://api.example.com"}
		if extra != nil {
			maps.Copy(m, map[string]string{"AUGUST_JOB_IMAGE": "j", "AUGUST_RUNNER_IMAGE": "r", "AUGUST_AGENT_IMAGE": "a"})
			maps.Copy(m, extra)
		}
		return m
	}
	tests := map[string]map[string]string{
		"github app missing key file":  app(nil),
		"github app key not pem":       app(map[string]string{"AUGUST_GITHUB_APP_PRIVATE_KEY_FILE": notPEM}),
		"github app bad id":            app(map[string]string{"AUGUST_GITHUB_APP_PRIVATE_KEY_FILE": keyFile, "AUGUST_GITHUB_APP_ID": "x"}),
		"github app without client id": {"AUGUST_GITHUB_APP_ID": "1"},
		"github app partly set":        app(map[string]string{"AUGUST_GITHUB_APP_PRIVATE_KEY_FILE": keyFile, "AUGUST_GITHUB_WEBHOOK_SECRET": ""}),
		"missing database url":         {"AUGUST_DATABASE_URL": " "},
		"run timeout not a duration":   {"AUGUST_RUN_TIMEOUT": "30"},
		"trusted proxy not an address": {"AUGUST_TRUSTED_PROXIES": "10.0.0.0/8, lb.internal"},
		"missing s3 bucket":            {"AUGUST_S3_BUCKET": ""},
		"missing secrets key":          {"AUGUST_SECRETS_KEY": ""},
		"secrets key not base64":       {"AUGUST_SECRETS_KEY": "not base64!"},
		"secrets key too short":        {"AUGUST_SECRETS_KEY": "c2hvcnQ="},
		"s3 key without secret":        {"AUGUST_S3_ACCESS_KEY": "ak"},
		"s3 endpoint not a url":        {"AUGUST_S3_ENDPOINT": "seaweedfs:8333"},
		"run timeout too short":        {"AUGUST_RUN_TIMEOUT": "5s"},
		"llm budget not a number":      {"AUGUST_LLM_RUN_BUDGET_USD": "lots"},
		"llm budget zero":              {"AUGUST_LLM_RUN_BUDGET_USD": "0"},
		"model provider unknown":       {llm.EnvProvider: "x"},
		"unknown env":                  {"AUGUST_ENV": "prod"},
		"unknown launcher":             {"AUGUST_LAUNCHER": "k8s"},
		"launcher without images":      launcher(nil),
		"launcher api over plain http": launcher(map[string]string{"AUGUST_JOB_API_URL": "http://api.example.com"}),
		"host network in production":   launcher(map[string]string{"AUGUST_ENV": "production", "AUGUST_JOB_NETWORK": "host"}),
		"dev gateway in staging":       launcher(map[string]string{"AUGUST_ENV": "staging", "AUGUST_DEV_GATEWAY": "host.docker.internal:8080"}),
		"dev gateway an ip":            launcher(map[string]string{"AUGUST_DEV_GATEWAY": "172.17.0.1:8080"}),
		"bad log level":                {"AUGUST_LOG_LEVEL": "loud"},
		"otlp endpoint without scheme": {"OTEL_EXPORTER_OTLP_ENDPOINT": "collector:4318"},
		"otlp endpoint wrong scheme":   {"OTEL_EXPORTER_OTLP_ENDPOINT": "grpc://c:4317"},
		"otlp endpoint unparsable":     {"OTEL_EXPORTER_OTLP_ENDPOINT": "http://[::1"},
		"public url with a path":       {"AUGUST_PUBLIC_URL": "https://example.com/app"},
		"public url not http":          {"AUGUST_PUBLIC_URL": "ftp://example.com"},
		"missing smtp url":             {"AUGUST_SMTP_URL": ""},
		"smtp url wrong scheme":        {"AUGUST_SMTP_URL": "http://mail:25"},
		"github id without secret":     {"AUGUST_GITHUB_CLIENT_ID": "id"},
		"github bad api url":           {"AUGUST_GITHUB_CLIENT_ID": "id", "AUGUST_GITHUB_CLIENT_SECRET": "s", "AUGUST_GITHUB_API_URL": "api"},
		"github bad web url":           {"AUGUST_GITHUB_CLIENT_ID": "id", "AUGUST_GITHUB_CLIENT_SECRET": "s", "AUGUST_GITHUB_URL": "gh"},
	}
	for name, env := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if _, err := Load(envMap(env)); !errors.Is(err, ErrInvalid) {
				t.Fatalf("Load() error = %v, want ErrInvalid", err)
			}
		})
	}
}
