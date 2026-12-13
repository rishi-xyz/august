package boot

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"maps"
	"os"
	"path"
	"time"

	"github.com/august-dev/august/runner/build"
	"github.com/august-dev/august/runner/compose"
	"github.com/august-dev/august/runner/result"
	"github.com/august-dev/august/runner/sandbox"
)

// composeLimits cap each compose service other than the app.
var composeLimits = sandbox.Limits{CPUs: 0.5, MemoryBytes: 512 << 20, DiskBytes: 2 * sandbox.GiB, PIDs: 256}

// appPlan is how to start the app, and the compose services around it.
type appPlan struct {
	name, image     string
	entrypoint, cmd []string
	// env is the compose service's environment, under August's.
	env map[string]string
	// file is the compose file, nil without one; before and after are its
	// other services, started before the app and once it is healthy (those
	// that depend on the app).
	file          *compose.File
	before, after []string
}

// planApp builds the app image and says how to start it.
func planApp(ctx context.Context, sb sandbox.Sandbox, req Request, env map[string]string) (*appPlan, error) {
	c := req.Config
	if c.App.Build.Compose == "" {
		image, err := buildImage(ctx, sb, req.Root, c)
		if err != nil {
			return nil, err
		}
		p := &appPlan{name: "app", image: image, env: env}
		if c.App.Start != "" {
			p.entrypoint, p.cmd = []string{"sh", "-c"}, []string{c.App.Start}
		}
		return p, nil
	}
	f, err := readCompose(req.Root, c.App.Build.Compose, env)
	if err != nil {
		return nil, err
	}
	svc, ok := f.Services[c.App.Build.Service]
	if !ok || svc.Build == nil {
		return nil, composeFailed(c.App.Build.Compose, "the app service "+result.CodeSpan(c.App.Build.Service, 100)+" is not a service built from the repository")
	}
	image, err := buildService(ctx, sb, req.Root, svc.Build)
	if err != nil {
		return nil, err
	}
	p := &appPlan{name: c.App.Build.Service, image: image, entrypoint: svc.Entrypoint, cmd: svc.Command, file: f}
	p.env = maps.Clone(svc.Environment)
	maps.Copy(p.env, env)
	if c.App.Start != "" {
		p.entrypoint, p.cmd = []string{"sh", "-c"}, []string{c.App.Start}
	}
	p.before, p.after = split(f, p.name)
	return p, nil
}

// readCompose parses the compose file; its ${VAR}s come from env.
func readCompose(root *os.Root, file string, env map[string]string) (*compose.File, error) {
	b, err := readFile(root, file, compose.MaxSize)
	if err != nil {
		return nil, composeFailed(file, err.Error())
	}
	f, err := compose.Parse(b, path.Dir(file), env)
	if err != nil {
		return nil, composeFailed(file, err.Error())
	}
	return f, nil
}

func readFile(root *os.Root, name string, maxSize int64) ([]byte, error) {
	f, err := root.Open(name)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	if info, err := f.Stat(); err != nil || !info.Mode().IsRegular() {
		return nil, fs.ErrInvalid
	}
	b, err := io.ReadAll(io.LimitReader(f, maxSize+1))
	if err == nil && int64(len(b)) > maxSize {
		err = errors.New("the file is too large")
	}
	return b, err
}

// split sorts the other services into those started before the app and
// those that depend on it, keeping the dependency order.
func split(f *compose.File, app string) (before, after []string) {
	order, _ := f.Order() // Parse refused cycles and unknown services
	needsApp := map[string]bool{app: true}
	for _, name := range order {
		for _, d := range f.Services[name].DependsOn {
			if needsApp[d.Service] {
				needsApp[name] = true
			}
		}
		switch {
		case name == app:
		case needsApp[name]:
			after = append(after, name)
		default:
			before = append(before, name)
		}
	}
	return before, after
}

// buildService builds a compose service's image from the repository.
func buildService(ctx context.Context, sb sandbox.Sandbox, root *os.Root, b *compose.Build) (string, error) {
	req := build.ForService(root, *b)
	if closer, ok := req.Context.(io.Closer); ok {
		defer func() { _ = closer.Close() }()
	}
	image, err := build.Dockerfile(ctx, sb, req)
	var be *build.Error
	if errors.As(err, &be) {
		return "", &Error{Blocker: be.Blocker(req.Dockerfile)}
	}
	return image, err
}

// startCompose starts the named compose services in order, each once its
// image is built or pulled, waiting for those with a health check.
func startCompose(ctx context.Context, sb sandbox.Sandbox, root *os.Root, f *compose.File, names []string) error {
	for _, name := range names {
		svc := f.Services[name]
		image, err := serviceImage(ctx, sb, root, name, svc)
		if err != nil {
			return err
		}
		c, err := sb.Start(ctx, sandbox.ContainerSpec{
			Name: name, Role: sandbox.RoleService, Image: image, Env: svc.Environment,
			Entrypoint: svc.Entrypoint, Cmd: svc.Command, Limits: composeLimits,
		})
		if err != nil {
			return serviceFailed(name, "it did not start: "+err.Error(), "")
		}
		if h := svc.Healthcheck; h != nil {
			if err := waitReady(ctx, sb, c, h.Test, min(max(h.Interval, 200*time.Millisecond), 5*time.Second)); err != nil {
				return err
			}
		}
	}
	return nil
}

// serviceImage builds the service, or pulls its image through the builder:
// image names in the repository are never resolved by the host.
func serviceImage(ctx context.Context, sb sandbox.Sandbox, root *os.Root, name string, svc compose.Service) (string, error) {
	if svc.Build != nil {
		return buildService(ctx, sb, root, svc.Build)
	}
	image, err := build.Pull(ctx, sb, svc.Image)
	var be *build.Error
	if errors.As(err, &be) {
		return "", serviceFailed(name, "its image "+result.CodeSpan(svc.Image, 200)+" could not be pulled: "+be.Reason, be.Log)
	}
	return image, err
}

func composeFailed(file, why string) *Error {
	return &Error{Blocker: result.Blocker{
		Step:   result.StepConfig,
		Title:  "The compose file cannot be used",
		Detail: result.CodeSpan(file, 200) + ": " + result.Truncate(why, 1000),
		SuggestedFix: "August reads each service's image or build, command, entrypoint, environment, depends_on and healthcheck. " +
			"Builds must use the repository, and service names must be host names. Or set `app.build.dockerfile` in august.yml instead.",
	}}
}
