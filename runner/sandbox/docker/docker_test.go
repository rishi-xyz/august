package docker

import (
	"slices"
	"testing"

	"github.com/moby/moby/client"

	"github.com/august-dev/august/runner/sandbox"
	"github.com/august-dev/august/runner/sandbox/sandboxtest"
)

func newProvider(t *testing.T) *Provider {
	t.Helper()
	p, err := New(t.Context(), Options{})
	if err != nil {
		t.Fatalf("docker provider (tests need a Docker daemon): %v", err)
	}
	t.Cleanup(func() { _ = p.Close() })
	return p
}

func TestConformance(t *testing.T) {
	t.Parallel()
	sandboxtest.Run(t, newProvider(t))
}

// TestHardening checks what the conformance suite cannot see: the settings
// Docker applies to a container and its network.
func TestHardening(t *testing.T) {
	t.Parallel()
	p := newProvider(t)
	s := sandboxtest.NewSandbox(t, p, sandbox.Spec{Limits: sandbox.Limits{CPUs: 2, MemoryBytes: 2 * sandbox.GiB, DiskBytes: sandbox.GiB, PIDs: 400}})
	c := sandboxtest.Sleeper(t, s, "box")

	ins, err := p.api.ContainerInspect(t.Context(), c.ID, client.ContainerInspectOptions{})
	if err != nil {
		t.Fatal(err)
	}
	h := ins.Container.HostConfig
	if h.NanoCPUs != 5e8 || h.Memory != sandbox.GiB/2 || h.MemorySwap != h.Memory || h.PidsLimit == nil || *h.PidsLimit != 100 {
		t.Errorf("resources = cpu %d, mem %d, swap %d, pids %v; want a quarter of the sandbox each", h.NanoCPUs, h.Memory, h.MemorySwap, h.PidsLimit)
	}
	if !slices.Equal(h.CapDrop, []string{"ALL"}) || slices.Contains(h.CapAdd, "NET_ADMIN") || h.Privileged {
		t.Errorf("capabilities: drop %v add %v privileged %v", h.CapDrop, h.CapAdd, h.Privileged)
	}
	if !slices.Contains(h.SecurityOpt, "no-new-privileges:true") || h.Runtime != string(s.Runtime()) {
		t.Errorf("security opts %v runtime %q", h.SecurityOpt, h.Runtime)
	}
	net, err := p.api.NetworkInspect(t.Context(), "august-run-"+s.ID(), client.NetworkInspectOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if !net.Network.Internal {
		t.Error("the sandbox network has a route out")
	}
	if _, err := p.Create(t.Context(), sandbox.Spec{RunID: "egress", Egress: []string{"example.com"}}); err == nil {
		t.Error("Create accepted an egress allowlist it cannot enforce yet")
	}
}
