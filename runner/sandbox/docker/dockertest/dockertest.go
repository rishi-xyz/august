// Package dockertest holds test helpers for code that runs sandboxes on
// Docker.
package dockertest

import (
	"archive/tar"
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sync"
	"syscall"
	"testing"

	"github.com/moby/moby/client"
)

var runner struct {
	once sync.Once
	ref  string
	err  error
}

// RunnerImage builds deploy/images/runner from a fresh static binary, once
// per test binary, and returns its reference.
func RunnerImage(t *testing.T) string {
	t.Helper()
	runner.once.Do(func() { runner.ref, runner.err = buildRunnerImage(t.Context(), t.TempDir()) })
	if runner.err != nil {
		t.Fatal(runner.err)
	}
	return runner.ref
}

// buildRunnerImage builds the image under a lock shared by every test
// process: test packages run in parallel, and two builds of one tag at once
// can fail.
func buildRunnerImage(ctx context.Context, dir string) (string, error) {
	lock, err := os.OpenFile(filepath.Join(os.TempDir(), "august-runner-image.lock"), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return "", err
	}
	defer func() { _ = lock.Close() }()
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX); err != nil { //nolint:gosec // a file descriptor fits an int
		return "", err
	}
	defer func() { _ = syscall.Flock(int(lock.Fd()), syscall.LOCK_UN) }() //nolint:gosec // as above
	_, self, _, _ := runtime.Caller(0)
	root := filepath.Join(filepath.Dir(self), "..", "..", "..")                                          // the runner module
	build := exec.CommandContext(ctx, "go", "build", "-o", filepath.Join(dir, "august"), "./cmd/august") //nolint:gosec // a test helper: fixed command, paths from this file
	build.Dir = root
	build.Env = append(os.Environ(), "CGO_ENABLED=0")
	if out, err := build.CombinedOutput(); err != nil {
		return "", fmt.Errorf("build august: %w\n%s", err, out)
	}
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	for name, src := range map[string]string{"Dockerfile": filepath.Join(root, "..", "deploy", "images", "runner", "Dockerfile"), "august": filepath.Join(dir, "august")} {
		b, err := os.ReadFile(src) //nolint:gosec // a test helper: fixed paths
		if err != nil {
			return "", err
		}
		if err := tw.WriteHeader(&tar.Header{Name: name, Mode: 0o755, Size: int64(len(b))}); err != nil {
			return "", err
		}
		_, _ = tw.Write(b)
	}
	if err := tw.Close(); err != nil {
		return "", err
	}
	api, err := client.New(client.FromEnv)
	if err != nil {
		return "", err
	}
	defer func() { _ = api.Close() }()
	const ref = "august-runner:test"
	res, err := api.ImageBuild(ctx, &buf, client.ImageBuildOptions{Tags: []string{ref}, Remove: true})
	if err != nil {
		return "", err
	}
	defer func() { _ = res.Body.Close() }()
	log, _ := io.ReadAll(res.Body)
	if bytes.Contains(log, []byte(`"errorDetail"`)) {
		return "", fmt.Errorf("build runner image: %s", log)
	}
	return ref, nil
}
