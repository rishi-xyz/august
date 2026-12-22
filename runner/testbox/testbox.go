// Package testbox gives tests of code that runs inside sandboxes (build,
// boot) a Docker sandbox with egress proxies, destroyed with the test, and
// repository checkouts to build.
package testbox

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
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
	Write(t, dir, files)
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = root.Close() })
	return root
}

// Write writes files (slash paths; directories are made) under dir.
func Write(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	for name, body := range files {
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

// Git runs git in dir, with no user config and a fixed author, and returns
// its trimmed output.
func Git(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...) //nolint:gosec // a test helper: the tests' own git commands
	cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.test",
		"GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.test")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

// Origin makes a repository with one commit per entry of commits (files
// by slash path, each laid over the last) and returns its file:// URL and
// the commits' SHAs.
func Origin(t *testing.T, commits ...map[string]string) (string, []string) {
	t.Helper()
	dir := t.TempDir()
	Git(t, dir, "init", "--quiet", "--initial-branch=main")
	var shas []string
	for _, files := range commits {
		Write(t, dir, files)
		Git(t, dir, "add", ".")
		Git(t, dir, "commit", "--quiet", "-m", "commit")
		shas = append(shas, Git(t, dir, "rev-parse", "HEAD"))
	}
	return "file://" + dir, shas
}
