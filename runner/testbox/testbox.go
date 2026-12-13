// Package testbox gives tests of code that runs inside sandboxes (build,
// boot) a Docker sandbox with egress proxies, destroyed with the test.
package testbox

import (
	"testing"

	"github.com/august-dev/august/runner/sandbox"
	"github.com/august-dev/august/runner/sandbox/docker"
	"github.com/august-dev/august/runner/sandbox/docker/dockertest"
	"github.com/august-dev/august/runner/sandbox/sandboxtest"
)

// New creates a sandbox on Docker, with the runner image for its proxies.
func New(t *testing.T, spec sandbox.Spec) sandbox.Sandbox {
	t.Helper()
	p, err := docker.New(t.Context(), docker.Options{EgressImage: dockertest.RunnerImage(t)})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = p.Close() })
	return sandboxtest.NewSandbox(t, p, spec)
}
