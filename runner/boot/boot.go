// Package boot brings a repository's app up in a run's sandbox: build,
// services, setup, start and health check (sandbox.md#boot-process). Every
// failure the repository can fix comes back as an *Error holding the
// Blocker finding that stops the run.
package boot

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"strconv"
	"time"

	"github.com/august-dev/august/runner/build"
	"github.com/august-dev/august/runner/config"
	"github.com/august-dev/august/runner/result"
	"github.com/august-dev/august/runner/sandbox"
)

// SetupTimeout bounds each setup command.
const SetupTimeout = 10 * time.Minute

// probeLimits are the health probe's: August's overhead, kept small.
var probeLimits = sandbox.Limits{CPUs: 0.1, MemoryBytes: 32 << 20, DiskBytes: 16 << 20, PIDs: 16}

// Request is one app to boot.
type Request struct {
	// Root is the checkout; Config the resolved config (detect.Resolve).
	Root   *os.Root
	Config config.Config
	// Secrets are the values of the secrets the config names, by name.
	Secrets map[string]string
	// ToolImage is the runner image, which holds `august probe`.
	ToolImage string
	// OnStep, when set, is told about each step as it begins.
	OnStep func(result.Step)
}

func (r Request) step(s result.Step) {
	if r.OnStep != nil {
		r.OnStep(s)
	}
}

// Result is a booted app.
type Result struct {
	App sandbox.Container
	// URL is where the app answers on the sandbox network.
	URL string
	// Users are the test accounts with their passwords, for the agent.
	Users []User
	// Image is the app image, and Env the environment the setup commands
	// got, so later commands (the repository's test suites) run the same way.
	Image string
	Env   map[string]string
}

// User is a test account with its password.
type User struct {
	Role     string `json:"role"`
	Email    string `json:"email"`
	Password string `json:"password"`
}

// Error is a boot failure the repository can fix.
type Error struct {
	Blocker result.Blocker
}

func (e *Error) Error() string { return "boot: " + e.Blocker.Title }

// Boot builds and starts the app in sb and waits until it is healthy.
// Errors other than *Error are August's own (the sandbox failed).
func Boot(ctx context.Context, sb sandbox.Sandbox, req Request) (*Result, error) {
	c := req.Config
	users, err := testUsers(c, req.Secrets)
	if err != nil {
		return nil, err
	}
	env, err := appEnv(c, req.Secrets)
	if err != nil {
		return nil, err
	}
	if c.App.Port == 0 {
		return nil, noPort()
	}
	req.step(result.StepBuild)
	plan, err := planApp(ctx, sb, req, env)
	if err != nil {
		return nil, err
	}
	req.step(result.StepServices)
	if err := startServices(ctx, sb, c.Services, req.ToolImage, c.Users); err != nil {
		return nil, err
	}
	if err := startCompose(ctx, sb, req.Root, plan.file, plan.before); err != nil {
		return nil, err
	}
	// The setup step creates the test users, so it gets their passwords.
	usersJSON, _ := json.Marshal(users) //nolint:gosec // G117: the passwords are meant for the setup commands
	cmdEnv := withEnv(plan.env, "AUGUST_TEST_USERS", string(usersJSON))
	req.step(result.StepSetup)
	if err := runSetup(ctx, sb, plan.image, c.Setup, cmdEnv); err != nil {
		return nil, err
	}
	req.step(result.StepStart)
	app, err := startApp(ctx, sb, plan)
	if err != nil {
		return nil, err
	}
	req.step(result.StepHealth)
	base := "http://" + app.Host() + ":" + strconv.Itoa(c.App.Port)
	if err := waitHealthy(ctx, sb, app, req.ToolImage, base+c.App.Health.Path, time.Duration(c.App.Health.Timeout)); err != nil {
		return nil, err
	}
	if err := startCompose(ctx, sb, req.Root, plan.file, plan.after); err != nil {
		return nil, err
	}
	return &Result{App: app, URL: base, Users: users, Image: plan.image, Env: cmdEnv}, nil
}

// buildImage builds the app image and turns a build failure into a blocker.
func buildImage(ctx context.Context, sb sandbox.Sandbox, root *os.Root, c config.Config) (string, error) {
	breq, err := build.Prepare(root, c)
	var be *build.Error
	if errors.As(err, &be) {
		return "", &Error{Blocker: be.Blocker(c.App.Build.Dockerfile)}
	}
	if err != nil {
		return "", err
	}
	if closer, ok := breq.Context.(interface{ Close() error }); ok {
		defer func() { _ = closer.Close() }()
	}
	image, err := build.Dockerfile(ctx, sb, breq)
	if errors.As(err, &be) {
		return "", &Error{Blocker: be.Blocker(breq.Dockerfile)}
	}
	return image, err
}

// appEnv is the app's environment: what the services tell it, then
// app.env, then the secrets, each overriding the one before.
func appEnv(c config.Config, secrets map[string]string) (map[string]string, error) {
	env := serviceEnv(c.Services)
	maps.Copy(env, c.App.Env)
	env["PORT"] = strconv.Itoa(c.App.Port)
	for _, name := range c.App.Secrets {
		v, ok := secrets[name]
		if !ok {
			return nil, missingSecret(name, "app.secrets")
		}
		env[name] = v
	}
	return env, nil
}

// testUsers pairs the config's users with their passwords.
func testUsers(c config.Config, secrets map[string]string) ([]User, error) {
	users := make([]User, 0, len(c.Users))
	for i, u := range c.Users {
		pw, ok := secrets[u.PasswordSecret]
		if !ok {
			return nil, missingSecret(u.PasswordSecret, fmt.Sprintf("users[%d].password_secret", i))
		}
		users = append(users, User{Role: u.Role, Email: u.Email, Password: pw})
	}
	return users, nil
}

func withEnv(env map[string]string, k, v string) map[string]string {
	out := maps.Clone(env)
	out[k] = v
	return out
}

func missingSecret(name, field string) *Error {
	return &Error{Blocker: result.Blocker{
		Step:         result.StepConfig,
		Title:        "A secret the config names is not set",
		Detail:       "`" + field + "` names the secret " + result.CodeSpan(name, 100) + ", which is not set for this repository.",
		SuggestedFix: "Add " + result.CodeSpan(name, 100) + " in the dashboard under the repository's secrets, or remove it from august.yml.",
	}}
}

func noPort() *Error {
	return &Error{Blocker: result.Blocker{
		Step:         result.StepStart,
		Title:        "The app's port is unknown",
		Detail:       "August could not detect which port the app listens on, so it cannot check that the app is up.",
		SuggestedFix: "Set `app.port` in august.yml. The app is also given the port as `PORT`.",
	}}
}
