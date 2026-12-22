package docker

import (
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"net"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	cerrdefs "github.com/containerd/errdefs"
	"github.com/moby/moby/client"

	"github.com/august-dev/august/runner/build"
	"github.com/august-dev/august/runner/sandbox"
	"github.com/august-dev/august/runner/sandbox/docker/dockertest"
	"github.com/august-dev/august/runner/sandbox/sandboxtest"
)

func newProvider(t *testing.T, o Options) *Provider {
	t.Helper()
	p, err := New(t.Context(), o)
	if err != nil {
		t.Fatalf("docker provider (tests need a Docker daemon): %v", err)
	}
	t.Cleanup(func() { _ = p.Close() })
	return p
}

func TestConformance(t *testing.T) {
	t.Parallel()
	sandboxtest.Run(t, newProvider(t, Options{}))
}

// TestHardening checks what the conformance suite cannot see: the settings
// Docker applies to a container and its network.
func TestHardening(t *testing.T) {
	t.Parallel()
	p := newProvider(t, Options{})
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
	p := newProvider(t, Options{EgressImage: dockertest.RunnerImage(t)})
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

// TestBuilderProxy checks that a builder gets the build proxy, which exists
// only while a builder does, and that other containers never get it.
func TestBuilderProxy(t *testing.T) {
	t.Parallel()
	p := newProvider(t, Options{EgressImage: dockertest.RunnerImage(t)})
	s := sandboxtest.NewSandbox(t, p, sandbox.Spec{Egress: []string{"example.com"}})
	app := sandboxtest.Sleeper(t, s, "app")
	b, err := s.Start(t.Context(), sandbox.ContainerSpec{Name: "builder", Role: sandbox.RoleBuilder, Image: build.Image, Entrypoint: []string{"sleep"}, Cmd: []string{"3600"}})
	if err != nil {
		t.Fatal(err)
	}
	proxyEnv := func(c sandbox.Container) string {
		_, out, _ := sandboxtest.Sh(t, s, c, "echo $HTTPS_PROXY")
		return strings.TrimSpace(out)
	}
	if got := proxyEnv(b); got != "http://egress-build:3128" {
		t.Errorf("builder proxy = %q", got)
	}
	if got := proxyEnv(app); got != "http://egress:3128" {
		t.Errorf("app proxy = %q", got)
	}
	ins, err := p.api.ContainerInspect(t.Context(), b.ID, client.ContainerInspectOptions{})
	if err != nil {
		t.Fatal(err)
	}
	caps := make([]string, 0, 2)
	for _, c := range ins.Container.HostConfig.CapAdd {
		caps = append(caps, strings.TrimPrefix(c, "CAP_"))
	}
	slices.Sort(caps)
	if h := ins.Container.HostConfig; !slices.Equal(caps, []string{"SETGID", "SETUID"}) || slices.Contains(h.SecurityOpt, "no-new-privileges:true") {
		t.Errorf("builder profile: caps %v, security %v", h.CapAdd, h.SecurityOpt)
	}
	buildProxy := "august-run-" + s.ID() + "-" + buildEgressName
	if !containerExists(t, p, buildProxy) {
		t.Fatal("no build proxy while a builder runs")
	}
	if err := s.Remove(t.Context(), b); err != nil {
		t.Fatal(err)
	}
	if containerExists(t, p, buildProxy) {
		t.Error("the build proxy outlived the last builder")
	}
}

// TestSideProxies checks that a scanner reaches its own hosts only, not
// the run's allowlist, and an agent the run's allowlist and its own hosts,
// each through a proxy that ends with the role's last container. It needs
// the internet.
func TestSideProxies(t *testing.T) {
	t.Parallel()
	tests := []struct {
		role        sandbox.Role
		proxy       string
		spec        sandbox.Spec
		reach, miss []string
	}{
		{
			role: sandbox.RoleScanner, proxy: scanEgressName,
			spec:  sandbox.Spec{Egress: []string{"example.com"}, ScanEgress: []string{"example.org"}},
			reach: []string{"example.org"}, miss: []string{"example.com"},
		},
		{
			role: sandbox.RoleAgent, proxy: agentEgressName,
			spec:  sandbox.Spec{Egress: []string{"example.com"}, AgentEgress: []string{"example.org"}},
			reach: []string{"example.org", "example.com"}, miss: []string{"example.net"},
		},
	}
	p := newProvider(t, Options{EgressImage: dockertest.RunnerImage(t)})
	for _, tt := range tests {
		t.Run(string(tt.role), func(t *testing.T) {
			t.Parallel()
			s := sandboxtest.NewSandbox(t, p, tt.spec)
			c, err := s.Start(t.Context(), sandbox.ContainerSpec{Name: "member", Role: tt.role, Image: sandboxtest.Image, Cmd: []string{"sleep", "3600"}})
			if err != nil {
				t.Fatal(err)
			}
			for _, host := range tt.reach {
				if !fetchThroughProxy(t, s, c, "http://"+host+"/") {
					t.Errorf("%s did not reach %s through its proxy", tt.role, host)
				}
			}
			for _, host := range tt.miss {
				if code, _, _ := sandboxtest.Sh(t, s, c, "wget -q -T 5 -O - http://"+host+"/"); code == 0 {
					t.Errorf("%s reached %s", tt.role, host)
				}
			}
			proxy := "august-run-" + s.ID() + "-" + tt.proxy
			if err := s.Remove(t.Context(), c); err != nil {
				t.Fatal(err)
			}
			if containerExists(t, p, proxy) {
				t.Errorf("the %s proxy outlived the role's last container", tt.role)
			}
		})
	}
}

// fetchThroughProxy fetches url in c, retrying while the proxy starts, and
// reports whether it got the example domains' page.
func fetchThroughProxy(t *testing.T, s sandbox.Sandbox, c sandbox.Container, url string) bool {
	t.Helper()
	for range 30 {
		if code, out, _ := sandboxtest.Sh(t, s, c, "wget -q -T 10 -O - "+url); code == 0 {
			return strings.Contains(out, "Example Domain")
		}
		time.Sleep(200 * time.Millisecond)
	}
	return false
}

func containerExists(t *testing.T, p *Provider, name string) bool {
	t.Helper()
	_, err := p.api.ContainerInspect(t.Context(), name, client.ContainerInspectOptions{})
	return err == nil
}

// TestLoadImage loads a tarball that names another image, as a hostile
// build could, and checks that the other image keeps its name.
func TestLoadImage(t *testing.T) {
	t.Parallel()
	p := newProvider(t, Options{})
	ctx := t.Context()
	for _, img := range []string{sandboxtest.Image, build.Image} {
		if err := p.ensureImage(ctx, img); err != nil {
			t.Fatal(err)
		}
	}
	victim := "august-victim-" + strings.ToLower(rand.Text())[:8] + ":1"
	if _, err := p.api.ImageTag(ctx, client.ImageTagOptions{Source: build.Image, Target: victim}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = p.api.ImageRemove(context.WithoutCancel(ctx), victim, client.ImageRemoveOptions{}) })
	victimID := imageID(t, p, victim)

	hostile := hostileTarball(t, p, sandboxtest.Image, victim)

	s := sandboxtest.NewSandbox(t, p, sandbox.Spec{})
	ref, err := s.LoadImage(ctx, bytes.NewReader(hostile.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	if ref != "august-run-"+s.ID()+":1" {
		t.Errorf("ref = %s", ref)
	}
	if imageID(t, p, victim) != victimID {
		t.Fatal("loading a hostile tarball retagged another image")
	}
	c, err := s.Start(ctx, sandbox.ContainerSpec{Name: "built", Role: sandbox.RoleApp, Image: ref, Cmd: []string{"echo", "ran"}})
	if err != nil || c.ID == "" {
		t.Fatalf("start the loaded image: %v", err)
	}

	other := sandboxtest.NewSandbox(t, p, sandbox.Spec{})
	for i, steal := range []string{ref, "docker.io/library/" + ref, imageID(t, p, ref), strings.TrimPrefix(imageID(t, p, ref), "sha256:")[:12]} {
		spec := sandbox.ContainerSpec{Name: fmt.Sprintf("thief-%d", i), Role: sandbox.RoleApp, Image: steal}
		if _, err := other.Start(ctx, spec); !errors.Is(err, sandbox.ErrInvalid) {
			t.Errorf("another sandbox started %q: %v", steal, err)
		}
	}

	small := sandboxtest.NewSandbox(t, p, sandbox.Spec{Limits: sandbox.Limits{CPUs: 1, MemoryBytes: sandbox.GiB, DiskBytes: 1 << 20, PIDs: 64}})
	if _, err := small.LoadImage(ctx, bytes.NewReader(hostile.Bytes())); !errors.Is(err, sandbox.ErrOverBudget) {
		t.Errorf("an image over the disk limit: %v, want ErrOverBudget", err)
	}
	if err := s.Destroy(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := p.api.ImageInspect(ctx, ref); !cerrdefs.IsNotFound(err) {
		t.Errorf("the loaded image outlived its sandbox: %v", err)
	}
	if _, err := p.api.ImageInspect(ctx, sandboxtest.Image); err != nil {
		t.Errorf("destroying the sandbox removed the identical shared image: %v", err)
	}
}

// hostileTarball saves img and names it victim everywhere a daemon reads
// names, as a compromised build could.
func hostileTarball(t *testing.T, p *Provider, img, victim string) bytes.Buffer {
	t.Helper()
	saved, err := p.api.ImageSave(t.Context(), []string{img})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = saved.Close() }()
	claim := func(v any) error {
		for _, m := range v.(map[string]any)["manifests"].([]any) {
			m.(map[string]any)["annotations"] = map[string]any{
				"io.containerd.image.name": "docker.io/library/" + victim, "org.opencontainers.image.ref.name": "1",
			}
		}
		return nil
	}
	var out bytes.Buffer
	if err := rewriteTarball(saved, &out, func(v any) error { return renameManifest(v, victim) }, claim); err != nil {
		t.Fatal(err)
	}
	return out
}

func imageID(t *testing.T, p *Provider, ref string) string {
	t.Helper()
	img, err := p.api.ImageInspect(t.Context(), ref)
	if err != nil {
		t.Fatal(err)
	}
	return img.ID
}

func TestPoolsExhaustedIsCapacity(t *testing.T) {
	t.Parallel()
	err := errors.New("Error response from daemon: all predefined address pools have been fully subnetted")
	if !poolsExhausted(err) || poolsExhausted(errors.New("network with name x already exists")) {
		t.Error("poolsExhausted misreads Docker's errors")
	}
}

func TestCheckImageRef(t *testing.T) {
	t.Parallel()
	own := "august-run-a"
	for ref, ok := range map[string]bool{
		"busybox:1.37.0": true, "august-run-a:1": true, "docker.io/library/august-run-a:2": true, "registry:5000/app:1": true,
		"august-run-b:1": false, "august-run-b": false, "docker.io/library/august-run-b:1": false, "library/august-run-b:1": false,
		"august-run-b@sha256:" + strings.Repeat("a", 64): false, "sha256:" + strings.Repeat("a", 64): false, "a7dbc319b143": false,
	} {
		if err := checkImageRef(ref, own); (err == nil) != ok {
			t.Errorf("checkImageRef(%q) = %v, want ok=%v", ref, err, ok)
		}
	}
}

// TestDevGateway: with Options.DevGateway, agents reach that one port on
// the Docker host through their proxy, as the local LLM gateway; the app
// does not, nor does the agent reach another port there.
func TestDevGateway(t *testing.T) {
	t.Parallel()
	ln, err := net.Listen("tcp", ":0") //nolint:gosec // all interfaces: containers reach it through the Docker host's gateway
	if err != nil {
		t.Fatal(err)
	}
	srv := &http.Server{ReadHeaderTimeout: 5 * time.Second, Handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("Example Domain (the dev gateway)"))
	})}
	go func() { _ = srv.Serve(ln) }()
	t.Cleanup(func() { _ = srv.Close() })
	port := strconv.Itoa(ln.Addr().(*net.TCPAddr).Port)
	p := newProvider(t, Options{EgressImage: dockertest.RunnerImage(t), DevGateway: "host.docker.internal:" + port})
	s := sandboxtest.NewSandbox(t, p, sandbox.Spec{AgentEgress: []string{"example.org"}})
	start := func(name string, role sandbox.Role) sandbox.Container {
		c, err := s.Start(t.Context(), sandbox.ContainerSpec{Name: name, Role: role, Image: sandboxtest.Image, Cmd: []string{"sleep", "3600"}})
		if err != nil {
			t.Fatal(err)
		}
		return c
	}
	app, agent := start("app", sandbox.RoleApp), start("agent", sandbox.RoleAgent)
	if !fetchThroughProxy(t, s, agent, "http://host.docker.internal:"+port+"/") {
		t.Error("the agent did not reach the dev gateway")
	}
	for c, url := range map[sandbox.Container]string{
		app:   "http://host.docker.internal:" + port + "/",
		agent: "http://host.docker.internal:1/",
	} {
		if code, _, _ := sandboxtest.Sh(t, s, c, "wget -q -T 5 -O - "+url); code == 0 {
			t.Errorf("%s reached %s", c.Name, url)
		}
	}
}
