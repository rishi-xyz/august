package docker

import (
	"archive/tar"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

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
	if _, err := p.Create(t.Context(), sandbox.Spec{RunID: "egress", Egress: []string{"example.com"}}); !errors.Is(err, sandbox.ErrUnavailable) {
		t.Errorf("allowlist without an egress image: %v, want ErrUnavailable", err)
	}
}

// TestEgress needs the internet: it fetches example.com through the proxy.
func TestEgress(t *testing.T) {
	t.Parallel()
	p, err := New(t.Context(), Options{EgressImage: runnerImage(t)})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = p.Close() })
	s := sandboxtest.NewSandbox(t, p, sandbox.Spec{Egress: []string{"example.com"}})
	box := sandboxtest.Sleeper(t, s, "box")

	var code int
	var out string
	for range 30 { // the proxy may still be starting
		if code, out, _ = sandboxtest.Sh(t, s, box, "wget -q -T 10 -O - http://example.com/"); code == 0 {
			break
		}
		time.Sleep(200 * time.Millisecond)
	}
	if code != 0 || !strings.Contains(out, "Example Domain") {
		t.Fatalf("allowlisted host through the proxy: %d, %d bytes", code, len(out))
	}
	// example.org serves the same page as example.com over plain HTTP, so only the allowlist stops it.
	for _, target := range []string{"http://example.org/", "http://1.1.1.1/", "http://169.254.169.254/"} {
		if code, _, _ := sandboxtest.Sh(t, s, box, "wget -q -T 5 -O - "+target); code == 0 {
			t.Errorf("reached %s, which is not on the allowlist", target)
		}
	}
	// Without the proxy settings there is no route at all.
	if code, _, _ := sandboxtest.Sh(t, s, box, "http_proxy= wget -q -T 5 -O - http://example.com/"); code == 0 {
		t.Error("reached example.com without the proxy")
	}
}

var runner struct {
	once sync.Once
	ref  string
	err  error
}

// runnerImage builds deploy/images/runner from a fresh static binary, once
// per test binary.
func runnerImage(t *testing.T) string {
	t.Helper()
	runner.once.Do(func() { runner.ref, runner.err = buildRunnerImage(t.Context(), t.TempDir()) })
	if runner.err != nil {
		t.Fatal(runner.err)
	}
	return runner.ref
}

func buildRunnerImage(ctx context.Context, dir string) (string, error) {
	build := exec.CommandContext(ctx, "go", "build", "-o", filepath.Join(dir, "august"), "../../cmd/august")
	build.Env = append(os.Environ(), "CGO_ENABLED=0")
	if out, err := build.CombinedOutput(); err != nil {
		return "", fmt.Errorf("build august: %w\n%s", err, out)
	}
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	for name, src := range map[string]string{"Dockerfile": "../../../deploy/images/runner/Dockerfile", "august": filepath.Join(dir, "august")} {
		b, err := os.ReadFile(src)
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
