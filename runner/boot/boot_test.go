package boot

import (
	"errors"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/august-dev/august/runner/config"
	"github.com/august-dev/august/runner/result"
	"github.com/august-dev/august/runner/sandbox"
	"github.com/august-dev/august/runner/sandbox/docker/dockertest"
	"github.com/august-dev/august/runner/sandbox/sandboxtest"
	"github.com/august-dev/august/runner/testbox"
)

// httpdDockerfile serves /health with busybox httpd; cmd replaces its
// command.
func httpdDockerfile(cmd string) string {
	if cmd == "" {
		cmd = "httpd -f -p $PORT -h /www"
	}
	return "FROM busybox:1.37.0\nRUN mkdir /www && echo ok > /www/health\nCMD [\"sh\", \"-c\", \"" + cmd + "\"]\n"
}

// app is a repository with httpdDockerfile(cmd) at its root.
func app(t *testing.T, cmd string) *os.Root {
	t.Helper()
	return testbox.Checkout(t, map[string]string{"Dockerfile": httpdDockerfile(cmd)})
}

// bootOK boots req and fails the test with the blocker on an error.
func bootOK(t *testing.T, sb sandbox.Sandbox, req Request) *Result {
	t.Helper()
	res, err := Boot(t.Context(), sb, req)
	if err != nil {
		var be *Error
		if errors.As(err, &be) {
			t.Fatalf("%v: %s\n%s", err, be.Blocker.Detail, be.Blocker.Logs)
		}
		t.Fatal(err)
	}
	return res
}

func baseConfig() config.Config {
	return config.Config{Version: config.Version, App: config.App{
		Build: config.Build{Dockerfile: "Dockerfile"}, Port: 8080,
		Health: config.Health{Path: "/health", Timeout: config.Duration(time.Minute)},
	}}
}

// TestBoot boots an app with services, setup, a secret and a test user.
// The setup command checks what it is given; the probe checks the app.
func TestBoot(t *testing.T) {
	t.Parallel()
	c := baseConfig()
	c.App.Secrets = []string{"API_KEY"}
	c.Services = map[string]config.Service{"postgres": {}, "redis": {}, "mailpit": {}, "oidc": {}}
	c.Users = []config.User{{Role: "admin", Email: "admin@example.test", PasswordSecret: "ADMIN_PW"}}
	c.Setup = []string{
		`test "$DATABASE_URL" = "postgres://august:august@postgres:5432/app?sslmode=disable"`,
		`nc -z postgres 5432 && nc -z redis 6379 && nc -z mailpit 1025`,
		`test "$API_KEY" = s3cret && echo "$AUGUST_TEST_USERS" | grep -q '"password":"pw"'`,
		`wget -q -O- "$OIDC_ISSUER/.well-known/openid-configuration" | grep -q '"issuer":"http://oidc:9400"'`,
		`wget -q -O- "$OIDC_ISSUER/authorize?client_id=$OIDC_CLIENT_ID&response_type=code&redirect_uri=http://app:8080/cb" | grep -q 'admin@example.test (admin)'`,
	}
	var steps []result.Step
	res := bootOK(t, testbox.New(t, sandbox.Spec{}), Request{
		Root: app(t, ""), Config: c, ToolImage: dockertest.RunnerImage(t),
		Secrets: map[string]string{"API_KEY": "s3cret", "ADMIN_PW": "pw"},
		OnStep:  func(s result.Step) { steps = append(steps, s) },
	})
	if want := []result.Step{result.StepBuild, result.StepServices, result.StepSetup, result.StepStart, result.StepHealth}; !slices.Equal(steps, want) {
		t.Errorf("steps = %v, want %v", steps, want)
	}
	if res.URL != "http://app.test:8080" || len(res.Users) != 1 || res.Users[0].Password != "pw" {
		t.Errorf("result = %+v", res)
	}
}

// TestBootBlockers checks each step's failure becomes its blocker, with
// the log that explains it.
func TestBootBlockers(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name               string
		cmd, health, setup string
		step               result.Step
		detail, log        string
	}{
		{name: "setup fails", setup: "echo migrating; exit 4", step: result.StepSetup, detail: "exited with code 4", log: "migrating"},
		{name: "app exits", cmd: "echo crashing; exit 1", step: result.StepStart, detail: "exited with code 1", log: "crashing"},
		{name: "unhealthy", health: "/missing", step: result.StepHealth, detail: "status 404"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			c := baseConfig()
			c.App.Health.Timeout = config.Duration(3 * time.Second)
			if tt.health != "" {
				c.App.Health.Path = tt.health
			}
			if tt.setup != "" {
				c.Setup = []string{tt.setup}
			}
			_, err := Boot(t.Context(), testbox.New(t, sandbox.Spec{}), Request{Root: app(t, tt.cmd), Config: c, ToolImage: dockertest.RunnerImage(t)})
			var be *Error
			if !errors.As(err, &be) {
				t.Fatalf("err = %v, want a blocker", err)
			}
			b := be.Blocker
			if b.Step != tt.step || !strings.Contains(b.Detail, tt.detail) || !strings.Contains(b.Logs, tt.log) {
				t.Errorf("blocker = %+v", b)
			}
		})
	}
}

// TestBootChecksConfigFirst: config problems stop the boot before any
// container starts (the sandbox is nil).
func TestBootChecksConfigFirst(t *testing.T) {
	t.Parallel()
	missing := baseConfig()
	missing.App.Secrets = []string{"STRIPE_KEY"}
	noPort := baseConfig()
	noPort.App.Port = 0
	for _, c := range []config.Config{missing, noPort} {
		_, err := Boot(t.Context(), nil, Request{Config: c})
		var be *Error
		if !errors.As(err, &be) {
			t.Fatalf("err = %v, want a blocker", err)
		}
	}
}

func TestServiceEnvAndImages(t *testing.T) {
	t.Parallel()
	both := serviceEnv(map[string]config.Service{"postgres": {}, "mysql": {}})
	if _, ok := both["DATABASE_URL"]; ok || both["MYSQL_URL"] == "" || both["POSTGRES_URL"] == "" {
		t.Errorf("two databases: %v; want no DATABASE_URL", both)
	}
	if got := serviceEnv(map[string]config.Service{"mysql": {}})["DATABASE_URL"]; !strings.HasPrefix(got, "mysql://") {
		t.Errorf("DATABASE_URL = %q", got)
	}
	for _, tt := range []struct{ name, version, want string }{
		{"postgres", "", "postgres:18-alpine"},
		{"postgres", "16", "postgres:16-alpine"},
		{"postgres", "16-bookworm", "postgres:16-bookworm"},
		{"mysql", "8.0", "mysql:8.0"},
		{"mailpit", "1.20.0", "axllent/mailpit:v1.20.0"},
	} {
		if got := presets[tt.name].image(tt.version); got != tt.want {
			t.Errorf("image(%s, %q) = %s, want %s", tt.name, tt.version, got, tt.want)
		}
	}
}

// TestMySQL checks the MySQL preset's readiness command against the image.
func TestMySQL(t *testing.T) {
	t.Parallel()
	sb := testbox.New(t, sandbox.Spec{})
	if err := startServices(t.Context(), sb, map[string]config.Service{"mysql": {}}, "", nil); err != nil {
		t.Fatal(err)
	}
}

const composeFile = `
services:
  web:
    build: ./web
    command: ["sh", "-c", "httpd -f -p 8080 -h /www"]
    environment:
      CACHE: cache:6379
      GREETING: ${GREETING:-hello}
    ports: ["8080:8080"]
    volumes: [".:/src"]
    depends_on:
      cache: { condition: service_healthy }
  cache:
    image: redis:7.4-alpine
    healthcheck:
      test: ["CMD", "redis-cli", "ping"]
      interval: 1s
  sidecar:
    image: busybox:1.37.0
    command: sleep 3600
    depends_on: [web]
    healthcheck:
      test: wget -q -O /dev/null http://web:8080/health
      interval: 1s
`

// TestBootCompose boots the web service of a compose file: built from its
// directory, after its cache (pulled through the builder) is healthy, and
// before the sidecar that depends on it.
func TestBootCompose(t *testing.T) {
	t.Parallel()
	c := baseConfig()
	c.App.Build = config.Build{Compose: "compose.yaml", Service: "web"}
	c.Setup = []string{`test "$CACHE" = cache:6379 && test "$GREETING" = hello && nc -z cache 6379`}
	sb := testbox.New(t, sandbox.Spec{})
	res := bootOK(t, sb, Request{
		Root:   testbox.Checkout(t, map[string]string{"compose.yaml": composeFile, "web/Dockerfile": httpdDockerfile("")}),
		Config: c, ToolImage: dockertest.RunnerImage(t),
	})
	if res.URL != "http://web.test:8080" {
		t.Errorf("url = %s", res.URL)
	}
	// The sidecar was started: its name is taken.
	if _, err := sb.Start(t.Context(), sandbox.ContainerSpec{Name: "sidecar", Role: sandbox.RoleService, Image: sandboxtest.Image}); !errors.Is(err, sandbox.ErrInvalid) {
		t.Errorf("sidecar not started: %v", err)
	}
}

func TestBootComposeBlockers(t *testing.T) {
	t.Parallel()
	c := baseConfig()
	c.App.Build = config.Build{Compose: "compose.yaml", Service: "cache"}
	_, err := Boot(t.Context(), nil, Request{Root: testbox.Checkout(t, map[string]string{"compose.yaml": composeFile}), Config: c})
	var be *Error
	if !errors.As(err, &be) || be.Blocker.Step != result.StepConfig || !strings.Contains(be.Blocker.Detail, "not a service built from the repository") {
		t.Errorf("an app service with no build: %v", err)
	}
}
