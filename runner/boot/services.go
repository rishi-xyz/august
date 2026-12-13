package boot

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/august-dev/august/runner/config"
	"github.com/august-dev/august/runner/idp"
	"github.com/august-dev/august/runner/result"
	"github.com/august-dev/august/runner/sandbox"
)

// ServiceTimeout bounds how long a service may take to become ready.
const ServiceTimeout = 2 * time.Minute

// Throwaway credentials: services live only on the run's private network
// and die with it.
const (
	dbUser     = "august"
	dbPassword = "august"
	dbName     = "app"
)

// preset is a service August knows how to run (config.ServiceKind).
type preset struct {
	repo string
	// tag is used when august.yml names no version.
	tag string
	// suffix is added to a bare version ("16" → "16-alpine").
	suffix string
	env    map[string]string
	// ready exits 0 once the service accepts connections. Each checks over
	// TCP: while the images initialise they listen on a socket only, so
	// a TCP check cannot pass before initialisation ends.
	ready  []string
	limits sandbox.Limits
	// appEnv is what the app is told about the service.
	appEnv map[string]string
	// tool runs the runner image (the request's ToolImage) with cmd,
	// instead of repo:tag.
	tool bool
	cmd  []string
}

// The mock identity provider's client, for the app; throwaway like the
// database credentials.
const (
	oidcIssuer       = "http://oidc:9400"
	oidcClientID     = "august-test"
	oidcClientSecret = "august-test-secret"
)

var presets = map[string]preset{
	"oidc": {
		tool: true,
		cmd:  []string{"idp", "-listen", ":9400", "-issuer", oidcIssuer, "-client-id", oidcClientID, "-client-secret", oidcClientSecret},
		// The runner image has no shell: its own probe checks readiness.
		ready:  []string{"/august", "probe", "-url", "http://127.0.0.1:9400/.well-known/openid-configuration", "-timeout", "5s"},
		limits: sandbox.Limits{CPUs: 0.25, MemoryBytes: 64 << 20, DiskBytes: 64 << 20, PIDs: 32},
		appEnv: map[string]string{"OIDC_ISSUER": oidcIssuer, "OIDC_CLIENT_ID": oidcClientID, "OIDC_CLIENT_SECRET": oidcClientSecret},
	},
	"postgres": {
		repo: "postgres", tag: "18-alpine", suffix: "-alpine",
		env:    map[string]string{"POSTGRES_USER": dbUser, "POSTGRES_PASSWORD": dbPassword, "POSTGRES_DB": dbName},
		ready:  []string{"pg_isready", "-h", "127.0.0.1", "-U", dbUser, "-d", dbName},
		limits: sandbox.Limits{CPUs: 0.5, MemoryBytes: 512 << 20, DiskBytes: 2 * sandbox.GiB, PIDs: 256},
		appEnv: map[string]string{"POSTGRES_URL": "postgres://" + dbUser + ":" + dbPassword + "@postgres:5432/" + dbName + "?sslmode=disable"},
	},
	"mysql": {
		repo: "mysql", tag: "8.4",
		env: map[string]string{
			"MYSQL_ROOT_PASSWORD": dbPassword, "MYSQL_DATABASE": dbName, "MYSQL_USER": dbUser, "MYSQL_PASSWORD": dbPassword,
		},
		ready:  []string{"mysqladmin", "ping", "--silent", "-h", "127.0.0.1", "-u" + dbUser, "-p" + dbPassword},
		limits: sandbox.Limits{CPUs: 0.5, MemoryBytes: 768 << 20, DiskBytes: 2 * sandbox.GiB, PIDs: 256},
		appEnv: map[string]string{"MYSQL_URL": "mysql://" + dbUser + ":" + dbPassword + "@mysql:3306/" + dbName},
	},
	"redis": {
		repo: "redis", tag: "7.4-alpine", suffix: "-alpine",
		ready:  []string{"redis-cli", "-h", "127.0.0.1", "ping"},
		limits: sandbox.Limits{CPUs: 0.25, MemoryBytes: 128 << 20, DiskBytes: 256 << 20, PIDs: 64},
		appEnv: map[string]string{"REDIS_URL": "redis://redis:6379"},
	},
	"mailpit": {
		repo: "axllent/mailpit", tag: "v1.35.0",
		ready:  []string{"/mailpit", "readyz"},
		limits: sandbox.Limits{CPUs: 0.25, MemoryBytes: 128 << 20, DiskBytes: 256 << 20, PIDs: 64},
		appEnv: map[string]string{"SMTP_URL": "smtp://mailpit:1025", "SMTP_HOST": "mailpit", "SMTP_PORT": "1025"},
	},
}

// image is the service's image for the version august.yml names.
func (p preset) image(version string) string {
	switch {
	case version == "":
		return p.repo + ":" + p.tag
	case p.suffix != "" && !strings.Contains(version, "-"):
		return p.repo + ":" + version + p.suffix
	case strings.HasPrefix(p.tag, "v") && !strings.HasPrefix(version, "v"):
		return p.repo + ":v" + version
	}
	return p.repo + ":" + version
}

// serviceEnv is what the app is told about its services. DATABASE_URL
// names the database when there is exactly one.
func serviceEnv(services map[string]config.Service) map[string]string {
	env := map[string]string{}
	for name := range services {
		maps.Copy(env, presets[name].appEnv)
	}
	_, pg := services["postgres"]
	_, my := services["mysql"]
	switch {
	case pg && !my:
		env["DATABASE_URL"] = env["POSTGRES_URL"]
	case my && !pg:
		env["DATABASE_URL"] = env["MYSQL_URL"]
	}
	return env
}

// startServices starts every service, then waits until all are ready. The
// identity provider runs toolImage and is given the test users, without
// their passwords: it signs anyone in who picks one.
func startServices(ctx context.Context, sb sandbox.Sandbox, services map[string]config.Service, toolImage string, users []config.User) error {
	names := slices.Sorted(maps.Keys(services))
	started := make(map[string]sandbox.Container, len(names))
	for _, name := range names {
		p, ok := presets[name]
		if !ok {
			return fmt.Errorf("boot: unknown service %q", name) // config validation refuses it first
		}
		spec := sandbox.ContainerSpec{Name: name, Role: sandbox.RoleService, Image: p.image(services[name].Version), Env: p.env, Limits: p.limits}
		if p.tool {
			spec.Image, spec.Cmd, spec.Env = toolImage, p.cmd, map[string]string{"AUGUST_IDP_USERS": idpUsers(users)}
		}
		c, err := sb.Start(ctx, spec)
		if err != nil {
			return serviceFailed(name, "it did not start: "+err.Error(), "")
		}
		started[name] = c
	}
	for _, name := range names {
		if err := waitReady(ctx, sb, started[name], presets[name].ready, 500*time.Millisecond); err != nil {
			return err
		}
	}
	return nil
}

// waitReady runs the readiness command every interval until it succeeds.
func waitReady(ctx context.Context, sb sandbox.Sandbox, c sandbox.Container, ready []string, interval time.Duration) error {
	ctx, cancel := context.WithTimeout(ctx, ServiceTimeout)
	defer cancel()
	for {
		res, err := sb.Exec(ctx, c, sandbox.ExecSpec{Cmd: ready, Timeout: 10 * time.Second})
		if err == nil && res.ExitCode == 0 {
			return nil
		}
		select {
		case <-ctx.Done():
			return serviceFailed(c.Name, "it was not ready within "+ServiceTimeout.String(), logs(context.WithoutCancel(ctx), sb, c))
		case <-time.After(interval):
		}
	}
}

// serviceFailed is a service's blocker: an august.yml preset, or a compose
// service (a name both have cannot start twice, so the name tells them apart).
func serviceFailed(name, why, log string) *Error {
	fix := "Check the service's image, command and healthcheck in the compose file. It runs on the run's private network: " +
		"other services are reachable by name, and the internet only at the hosts in `network.allow`."
	if _, ok := presets[name]; ok {
		fix = "Check `services." + name + ".version` in august.yml names a published version of the image, " +
			"or remove the version to use the default."
	}
	return &Error{Blocker: result.Blocker{
		Step:         result.StepServices,
		Title:        "The " + name + " service did not start",
		Detail:       "The " + name + " service, which the app needs, failed: " + why + ".",
		Logs:         result.Tail(log, result.MaxLogLines),
		SuggestedFix: fix,
	}}
}

// idpUsers is the users as the identity provider reads them.
func idpUsers(users []config.User) string {
	list := make([]idp.User, 0, len(users))
	for _, u := range users {
		list = append(list, idp.User{Email: u.Email, Role: u.Role})
	}
	b, _ := json.Marshal(list)
	return string(b)
}
