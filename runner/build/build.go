// Package build builds the app image from the repository's Dockerfile
// inside the run's sandbox, with rootless BuildKit in a builder container,
// so untrusted build steps never run on the host (ADR-0009).
package build

import (
	"archive/tar"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"path"
	"strings"
	"time"

	"github.com/august-dev/august/runner/result"
	"github.com/august-dev/august/runner/sandbox"
)

// Image is the pinned rootless BuildKit image.
const Image = "moby/buildkit:v0.26.3-rootless"

// Limits of a build (sandbox.md#limits).
const (
	Timeout = 15 * time.Minute
	// readyTimeout bounds BuildKit's start.
	readyTimeout = time.Minute
	// maxLog bounds the build output kept in memory.
	maxLog = 4 << 20
)

// Paths inside the builder; BuildKit runs as this uid.
const (
	builderUID = 1000
	home       = "/home/user"
	contextDir = home + "/ctx"
	outFile    = home + "/image.tar"
	builder    = "builder"
)

// Request is one image to build.
type Request struct {
	// Context is a tar stream of the repository, as repo.Tar makes it,
	// with its files under "ctx/" and owned by uid 1000.
	Context io.Reader
	// Dockerfile is its path in the repository.
	Dockerfile string
	// Limits caps the builder within the sandbox's budget; zero fields take
	// the default share.
	Limits sandbox.Limits
}

// Error is a failed build; Log holds BuildKit's output.
type Error struct {
	Reason string
	Log    string
}

func (e *Error) Error() string { return "build: " + e.Reason }

// Blocker explains the failure as the finding that stops the run.
func (e *Error) Blocker(dockerfile string) result.Blocker {
	return result.Blocker{
		Step:   result.StepBuild,
		Title:  "The app image did not build",
		Detail: "Building " + result.CodeSpan(dockerfile, 200) + " failed: " + result.CodeSpan(e.Reason, 300) + ".",
		Logs:   result.Tail(e.Log, result.MaxLogLines),
		SuggestedFix: "Check that the Dockerfile builds with `docker build` from the repository root. " +
			"During the build only package and image registries are reachable, plus the hosts in `network.allow`.",
	}
}

// Dockerfile builds req in sb and returns the image to start the app from.
// The builder is removed afterwards, taking the build proxy with it.
func Dockerfile(ctx context.Context, sb sandbox.Sandbox, req Request) (string, error) {
	file := path.Clean(req.Dockerfile)
	if file == "." || strings.HasPrefix(file, "..") || path.IsAbs(file) {
		return "", &Error{Reason: fmt.Sprintf("%q is not a path inside the repository", req.Dockerfile)}
	}
	ctx, cancel := context.WithTimeout(ctx, Timeout)
	defer cancel()
	b, err := sb.Start(ctx, sandbox.ContainerSpec{
		Name: builder, Role: sandbox.RoleBuilder, Image: Image, Limits: req.Limits,
		Cmd: []string{"--oci-worker-no-process-sandbox"},
	})
	if err != nil {
		return "", fmt.Errorf("start builder: %w", err)
	}
	defer func() { _ = sb.Remove(context.WithoutCancel(ctx), b) }()
	if err := ready(ctx, sb, b); err != nil {
		return "", err
	}
	if err := sb.CopyIn(ctx, b, home, req.Context); err != nil {
		return "", fmt.Errorf("copy the repository into the builder: %w", err)
	}
	if err := run(ctx, sb, b, file); err != nil {
		return "", err
	}
	return load(ctx, sb, b)
}

// ready waits until BuildKit answers.
func ready(ctx context.Context, sb sandbox.Sandbox, b sandbox.Container) error {
	deadline := time.Now().Add(readyTimeout)
	var out bytes.Buffer
	for time.Now().Before(deadline) {
		out.Reset()
		res, err := sb.Exec(ctx, b, sandbox.ExecSpec{Cmd: []string{"buildctl", "debug", "workers"}, Stdout: &out, Stderr: &out, Timeout: 10 * time.Second})
		if err != nil {
			return fmt.Errorf("wait for BuildKit: %w", err)
		}
		if res.ExitCode == 0 {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(250 * time.Millisecond):
		}
	}
	return &Error{Reason: "BuildKit did not start within " + readyTimeout.String(), Log: out.String()}
}

// run builds the Dockerfile into an image tarball in the builder. Build
// steps get the builder's proxy settings, so they reach registries and
// nothing else.
func run(ctx context.Context, sb sandbox.Sandbox, b sandbox.Container, file string) error {
	proxy := "http://egress-build:3128"
	args := []string{
		"buildctl", "build", "--progress=plain", "--frontend=dockerfile.v0",
		"--local", "context=" + contextDir, "--local", "dockerfile=" + path.Join(contextDir, path.Dir(file)),
		"--opt", "filename=" + path.Base(file),
		"--output", "type=docker,name=august-build,dest=" + outFile,
	}
	for _, k := range []string{"HTTP_PROXY", "HTTPS_PROXY", "http_proxy", "https_proxy"} {
		args = append(args, "--opt", "build-arg:"+k+"="+proxy)
	}
	args = append(args, "--opt", "build-arg:NO_PROXY=localhost,127.0.0.1", "--opt", "build-arg:no_proxy=localhost,127.0.0.1")
	log := &capped{max: maxLog}
	res, err := sb.Exec(ctx, b, sandbox.ExecSpec{Cmd: args, Stdout: log, Stderr: log})
	switch {
	case err != nil && errors.Is(err, context.DeadlineExceeded):
		return &Error{Reason: "the build took longer than " + Timeout.String(), Log: log.String()}
	case err != nil:
		return fmt.Errorf("run the build: %w", err)
	case res.ExitCode != 0:
		return &Error{Reason: failure(log.String()), Log: log.String()}
	}
	return nil
}

// failure picks BuildKit's error line out of the log.
func failure(log string) string {
	lines := strings.Split(strings.TrimSpace(log), "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		if l := strings.TrimSpace(lines[i]); strings.HasPrefix(l, "error:") || strings.HasPrefix(l, "ERROR:") {
			return strings.TrimSpace(l[len("error:"):])
		}
	}
	return "buildctl failed"
}

// load copies the image tarball out of the builder and into the provider.
func load(ctx context.Context, sb sandbox.Sandbox, b sandbox.Container) (string, error) {
	rc, err := sb.CopyOut(ctx, b, outFile)
	if err != nil {
		return "", fmt.Errorf("copy the image out of the builder: %w", err)
	}
	defer func() { _ = rc.Close() }()
	// CopyOut wraps the file in a tar archive of its own.
	tr := tar.NewReader(rc)
	if _, err := tr.Next(); err != nil {
		return "", fmt.Errorf("read the image out of the builder: %w", err)
	}
	ref, err := sb.LoadImage(ctx, tr)
	if err != nil {
		return "", fmt.Errorf("load the built image: %w", err)
	}
	return ref, nil
}

// capped keeps about the last max bytes written to it: a failure is at the
// end of the log.
type capped struct {
	buf []byte
	max int
}

func (c *capped) Write(p []byte) (int, error) {
	c.buf = append(c.buf, p...)
	if len(c.buf) > 2*c.max {
		c.buf = append(c.buf[:0], c.buf[len(c.buf)-c.max:]...)
	}
	return len(p), nil
}

func (c *capped) String() string {
	if len(c.buf) > c.max {
		return string(c.buf[len(c.buf)-c.max:])
	}
	return string(c.buf)
}
