// Package testbox gives tests of code that runs inside sandboxes (build,
// boot) a Docker sandbox with egress proxies, destroyed with the test, and
// repository checkouts to build.
package testbox

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/august-dev/august/runner/sandbox"
	"github.com/august-dev/august/runner/sandbox/docker"
	"github.com/august-dev/august/runner/sandbox/docker/dockertest"
	"github.com/august-dev/august/runner/sandbox/sandboxtest"
)

// New creates a sandbox on Docker, with the runner image for its proxies.
func New(t *testing.T, spec sandbox.Spec) sandbox.Sandbox {
	t.Helper()
	return sandboxtest.NewSandbox(t, Provider(t), spec)
}

// Provider connects to Docker, with the runner image for the proxies of
// the sandboxes it creates; it is closed with the test.
func Provider(t *testing.T) *docker.Provider {
	t.Helper()
	p, err := docker.New(t.Context(), docker.Options{EgressImage: dockertest.RunnerImage(t)})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = p.Close() })
	return p
}

// Checkout writes files (slash paths; directories are made) into a new
// directory and opens it as a repository checkout, closed with the test.
func Checkout(t *testing.T, files map[string]string) *os.Root {
	t.Helper()
	dir := t.TempDir()
	for name, body := range files {
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = root.Close() })
	return root
}
