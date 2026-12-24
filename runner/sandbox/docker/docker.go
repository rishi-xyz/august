// Package docker is the sandbox provider for a Docker daemon: local
// development and August's MVP cloud (ADR-0005). Containers run under gVisor
// (runsc) when the daemon has it, on an internal network with no route out,
// with all capabilities dropped except a short list, no-new-privileges, and
// CPU, memory and pid caps from the sandbox's Budget.
package docker

import (
	"context"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"time"

	cerrdefs "github.com/containerd/errdefs"
	"github.com/moby/moby/client"

	"github.com/august-dev/august/runner/sandbox"
)

// Labels on every Docker resource the provider creates.
const (
	// LabelRun holds the sandbox's run ID; Destroy and Sweep select by it.
	LabelRun = "dev.august.sandbox"
	// LabelExpires holds the Unix time after which Sweep destroys the sandbox.
	LabelExpires = "dev.august.expires"
)

// Options configures New.
type Options struct {
	// EgressImage runs a sandbox's egress proxy: an image whose entrypoint
	// is the august binary (deploy/images/runner). Without it, a spec with
	// an egress allowlist is refused.
	EgressImage string
	// DevGateway ("host:port", egress.CheckDevHost) is one address agent
	// proxies may dial although it is private: the control plane's LLM
	// gateway on a developer's machine, or, in a self-hosted run, the
	// customer's own model server (Ollama). Agent proxies then also resolve host.docker.internal to the
	// Docker host. The control plane refuses it outside AUGUST_ENV=local.
	DevGateway string
	Log        *slog.Logger
	// Now is the clock; nil means time.Now.
	Now func() time.Time
}

// Provider creates sandboxes on the Docker daemon named by the DOCKER_HOST
// environment (the local socket by default).
type Provider struct {
	api         *client.Client
	egressImage string
	devGateway  string
	log         *slog.Logger
	now         func() time.Time
	runtimes    map[sandbox.Runtime]bool
}

var _ sandbox.Provider = (*Provider)(nil)

// New connects to the daemon and finds out which runtimes it offers.
// Without a reachable daemon the error wraps sandbox.ErrUnavailable.
func New(ctx context.Context, o Options) (*Provider, error) {
	api, err := client.New(client.FromEnv)
	if err != nil {
		return nil, fmt.Errorf("%w: docker client: %w", sandbox.ErrUnavailable, err)
	}
	info, err := api.Info(ctx, client.InfoOptions{})
	if err != nil {
		_ = api.Close()
		return nil, fmt.Errorf("%w: docker daemon: %w", sandbox.ErrUnavailable, err)
	}
	p := &Provider{api: api, egressImage: o.EgressImage, devGateway: o.DevGateway, log: o.Log, now: o.Now, runtimes: map[sandbox.Runtime]bool{}}
	if p.log == nil {
		p.log = slog.New(slog.DiscardHandler)
	}
	if p.now == nil {
		p.now = time.Now
	}
	for name := range info.Info.Runtimes {
		p.runtimes[sandbox.Runtime(name)] = true
	}
	return p, nil
}

// Close releases the daemon connection.
func (p *Provider) Close() error { return p.api.Close() }

// Name is "docker".
func (*Provider) Name() string { return "docker" }

// Create makes the sandbox's internal network and, if the spec has an
// egress allowlist, starts the egress proxy: the one container that is also
// on a network with a route out.
func (p *Provider) Create(ctx context.Context, spec sandbox.Spec) (sandbox.Sandbox, error) {
	spec = spec.WithDefaults()
	if err := spec.Validate(); err != nil {
		return nil, err
	}
	if len(spec.Egress) > 0 && p.egressImage == "" {
		return nil, fmt.Errorf("%w: an egress allowlist needs Options.EgressImage", sandbox.ErrUnavailable)
	}
	runtime, err := p.runtime(spec.Runtime)
	if err != nil {
		return nil, err
	}
	s := &box{
		p: p, spec: spec, runtime: runtime, budget: sandbox.NewBudget(spec.Limits),
		network: "august-run-" + spec.RunID,
		labels:  labels(spec, p.now()), containers: map[string]member{},
	}
	// Every network is made here, so a run never fails for capacity halfway
	// through: the routed one, for egress proxies, whenever the provider can
	// start them (a build needs one even when the run allows no hosts).
	if err := p.createNetwork(ctx, s.network, true, s.labels); err != nil {
		return nil, err
	}
	if p.egressImage != "" {
		if err := p.createNetwork(ctx, s.network+"-out", false, s.labels); err != nil {
			_ = p.destroy(context.WithoutCancel(ctx), spec.RunID)
			return nil, err
		}
	}
	if len(spec.Egress) > 0 {
		if _, err := s.startProxy(ctx, egressName, spec.Egress); err != nil {
			_ = p.destroy(context.WithoutCancel(ctx), spec.RunID)
			return nil, err
		}
	}
	return s, nil
}

// createNetwork makes a bridge network; internal ones have no route out.
func (p *Provider) createNetwork(ctx context.Context, name string, internal bool, labels map[string]string) error {
	_, err := p.api.NetworkCreate(ctx, name, client.NetworkCreateOptions{Driver: "bridge", Internal: internal, Labels: labels})
	if err != nil && poolsExhausted(err) {
		return fmt.Errorf("%w: create network %s: %w", sandbox.ErrCapacity, name, err)
	}
	if err != nil {
		return fmt.Errorf("create network %s: %w", name, err)
	}
	return nil
}

// poolsExhausted reports Docker's out-of-address-pools error, which has no
// error type of its own. A runner host should configure large
// default-address-pools (sandbox.md#host-setup).
func poolsExhausted(err error) bool {
	return strings.Contains(err.Error(), "all predefined address pools have been fully subnetted")
}

// runtime picks the requested runtime, or the strongest the daemon has.
func (p *Provider) runtime(want sandbox.Runtime) (sandbox.Runtime, error) {
	if want != "" {
		if !p.runtimes[want] {
			return "", fmt.Errorf("%w: the docker daemon has no %s runtime", sandbox.ErrUnavailable, want)
		}
		return want, nil
	}
	if p.runtimes[sandbox.RuntimeGVisor] {
		return sandbox.RuntimeGVisor, nil
	}
	p.log.Warn("sandbox: gVisor (runsc) is not installed; containers run under runc, which isolates untrusted code less well")
	return sandbox.RuntimeRunc, nil
}

// labels are the spec's labels plus the provider's own.
func labels(spec sandbox.Spec, now time.Time) map[string]string {
	l := make(map[string]string, len(spec.Labels)+2)
	for k, v := range spec.Labels {
		l[k] = v
	}
	l[LabelRun] = spec.RunID
	l[LabelExpires] = strconv.FormatInt(now.Add(spec.TTL).Unix(), 10)
	return l
}

// Sweep destroys every sandbox whose TTL has passed.
func (p *Provider) Sweep(ctx context.Context) (int, error) {
	f := client.Filters{}.Add("label", LabelRun)
	nets, err := p.api.NetworkList(ctx, client.NetworkListOptions{Filters: f})
	if err != nil {
		return 0, fmt.Errorf("sweep: list networks: %w", err)
	}
	n, done := 0, map[string]bool{}
	for _, net := range nets.Items {
		expires, err := strconv.ParseInt(net.Labels[LabelExpires], 10, 64)
		if (err == nil && p.now().Unix() < expires) || done[net.Labels[LabelRun]] {
			continue
		}
		done[net.Labels[LabelRun]] = true
		if err := p.destroy(ctx, net.Labels[LabelRun]); err != nil {
			return n, err
		}
		n++
	}
	return n, p.sweepImages(ctx)
}

// destroy removes every container and the network labeled with runID.
func (p *Provider) destroy(ctx context.Context, runID string) error {
	f := client.Filters{}.Add("label", LabelRun+"="+runID)
	cs, err := p.api.ContainerList(ctx, client.ContainerListOptions{All: true, Filters: f})
	if err != nil {
		return fmt.Errorf("sandbox %s: list containers: %w", runID, err)
	}
	for _, c := range cs.Items {
		_, err := p.api.ContainerRemove(ctx, c.ID, client.ContainerRemoveOptions{Force: true, RemoveVolumes: true})
		if err != nil && !cerrdefs.IsNotFound(err) {
			return fmt.Errorf("sandbox %s: remove container: %w", runID, err)
		}
	}
	nets, err := p.api.NetworkList(ctx, client.NetworkListOptions{Filters: f})
	if err != nil {
		return fmt.Errorf("sandbox %s: list networks: %w", runID, err)
	}
	for _, n := range nets.Items {
		if _, err := p.api.NetworkRemove(ctx, n.ID, client.NetworkRemoveOptions{}); err != nil && !cerrdefs.IsNotFound(err) {
			return fmt.Errorf("sandbox %s: remove network: %w", runID, err)
		}
	}
	return p.removeImages(ctx, runID)
}
