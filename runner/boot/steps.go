package boot

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/august-dev/august/runner/result"
	"github.com/august-dev/august/runner/sandbox"
)

// runSetup runs each setup command in a fresh container from the app
// image, in order, after the services are ready.
func runSetup(ctx context.Context, sb sandbox.Sandbox, image string, commands []string, env map[string]string) error {
	for i, cmd := range commands {
		if err := runOne(ctx, sb, sandbox.ContainerSpec{
			Name: "setup-" + strconv.Itoa(i+1), Role: sandbox.RoleApp, Image: image, Env: env,
			Entrypoint: []string{"sh", "-c"}, Cmd: []string{cmd},
		}); err != nil {
			return err
		}
	}
	return nil
}

// runOne runs a setup command to its end and removes its container.
func runOne(ctx context.Context, sb sandbox.Sandbox, spec sandbox.ContainerSpec) error {
	cmd := spec.Cmd[0]
	c, err := sb.Start(ctx, spec)
	if err != nil {
		return setupFailed(cmd, "it did not start: "+err.Error(), "")
	}
	defer func() { _ = sb.Remove(context.WithoutCancel(ctx), c) }()
	wctx, cancel := context.WithTimeout(ctx, SetupTimeout)
	defer cancel()
	code, err := sb.Wait(wctx, c)
	switch {
	case errors.Is(wctx.Err(), context.DeadlineExceeded) && ctx.Err() == nil:
		return setupFailed(cmd, "it ran longer than "+SetupTimeout.String(), logs(ctx, sb, c))
	case err != nil:
		return err
	case code != 0:
		return setupFailed(cmd, "it exited with code "+strconv.Itoa(code), logs(ctx, sb, c))
	}
	return nil
}

func setupFailed(cmd, why, log string) *Error {
	return &Error{Blocker: result.Blocker{
		Step:   result.StepSetup,
		Title:  "A setup command failed",
		Detail: "The setup command " + result.CodeSpan(cmd, 200) + " failed: " + why + ".",
		Logs:   result.Tail(log, result.MaxLogLines),
		SuggestedFix: "Setup commands run in order in the app image, after the services are ready, with the app's environment " +
			"(`DATABASE_URL` and the others) and the test users as JSON in `AUGUST_TEST_USERS`. Check the command works there.",
	}}
}

// startApp starts the app: the image's own command, or start through sh.
func startApp(ctx context.Context, sb sandbox.Sandbox, image, start string, env map[string]string) (sandbox.Container, error) {
	spec := sandbox.ContainerSpec{Name: "app", Role: sandbox.RoleApp, Image: image, Env: env}
	if start != "" {
		spec.Entrypoint, spec.Cmd = []string{"sh", "-c"}, []string{start}
	}
	app, err := sb.Start(ctx, spec)
	if err != nil {
		return sandbox.Container{}, appFailed(result.StepStart, "The app did not start", "starting its container failed: "+err.Error(), "")
	}
	return app, nil
}

// exited is how a container ended.
type exited struct {
	app  bool
	code int
	err  error
}

// waitHealthy runs the probe until the app answers, the app exits, or
// timeout passes.
func waitHealthy(ctx context.Context, sb sandbox.Sandbox, app sandbox.Container, toolImage, url string, timeout time.Duration) error {
	probe, err := sb.Start(ctx, sandbox.ContainerSpec{
		Name: "probe", Role: sandbox.RoleService, Image: toolImage, Limits: probeLimits,
		Cmd: []string{"probe", "-url", url, "-timeout", timeout.String()},
	})
	if err != nil {
		return fmt.Errorf("start the health probe: %w", err)
	}
	defer func() { _ = sb.Remove(context.WithoutCancel(ctx), probe) }()
	wctx, cancel := context.WithCancel(ctx)
	defer cancel()
	done := make(chan exited, 2)
	go func() { code, err := sb.Wait(wctx, app); done <- exited{app: true, code: code, err: err} }()
	go func() { code, err := sb.Wait(wctx, probe); done <- exited{code: code, err: err} }()
	first := <-done
	switch {
	case first.err != nil:
		return first.err
	case first.app:
		return appFailed(result.StepStart, "The app exited while starting",
			"it exited with code "+strconv.Itoa(first.code)+" before answering "+url, logs(ctx, sb, app))
	case first.code != 0:
		why := "it did not answer " + url + " with a 2xx within " + timeout.String() + ". The probe saw: " + logs(ctx, sb, probe)
		return appFailed(result.StepHealth, "The app did not become healthy", why, logs(ctx, sb, app))
	}
	return nil
}

func appFailed(step result.Step, title, why, log string) *Error {
	return &Error{Blocker: result.Blocker{
		Step: step, Title: title,
		Detail: "The app " + result.Truncate(why, 1000) + ".",
		Logs:   result.Tail(log, result.MaxLogLines),
		SuggestedFix: "Check that the app listens on `0.0.0.0` (not `localhost`) at the port given as `PORT`, and that `app.health.path` " +
			"answers 2xx without signing in. Missing configuration usually shows in the log above; set it in `app.env` or `app.secrets`.",
	}}
}

// logs is the container's output so far, for a blocker.
func logs(ctx context.Context, sb sandbox.Sandbox, c sandbox.Container) string {
	rc, err := sb.Logs(ctx, c)
	if err != nil {
		return "(logs unavailable: " + err.Error() + ")"
	}
	defer func() { _ = rc.Close() }()
	return result.ReadTail(rc)
}
