package docker

import (
	"context"
	"fmt"
	"slices"
	"strings"

	cerrdefs "github.com/containerd/errdefs"
	"github.com/moby/moby/client"

	"github.com/august-dev/august/runner/sandbox"
)

const (
	// egressName is the runtime proxy's host name on the sandbox network.
	egressName = "egress"
	// buildEgressName is the build proxy's, which also reaches registries.
	buildEgressName = "egress-build"
	egressPort      = "3128"
)

// egressLimits are a proxy's own, outside the run's budget: it is August's
// overhead, not the customer's.
var egressLimits = sandbox.Limits{CPUs: 0.5, MemoryBytes: 128 << 20, PIDs: 64}

// startProxy starts an egress proxy allowing hosts, on a second network that
// has a route out, joined to the sandbox network under name. Only proxies
// are on that network, and they dial only allowlisted, public destinations.
func (s *box) startProxy(ctx context.Context, name string, hosts []string) (string, error) {
	if s.p.egressImage == "" {
		return "", fmt.Errorf("%w: egress needs Options.EgressImage", sandbox.ErrUnavailable)
	}
	out := s.network + "-out"
	if !s.outNetwork {
		if _, err := s.p.api.NetworkCreate(ctx, out, client.NetworkCreateOptions{Driver: "bridge", Labels: s.labels}); err != nil {
			return "", fmt.Errorf("sandbox %s: create egress network: %w", s.spec.RunID, err)
		}
		s.outNetwork = true
	}
	c := sandbox.ContainerSpec{
		Name: name, Role: sandbox.RoleService, Image: s.p.egressImage, User: "65532:65532",
		Cmd: []string{"egress", "-listen", ":" + egressPort, "-allow", strings.Join(hosts, ",")},
	}
	return s.create(ctx, c, egressLimits, placement{networks: []string{out, s.network}, readOnly: true})
}

// acquireBuildProxy starts the build proxy for the first builder.
func (s *box) acquireBuildProxy(ctx context.Context) error {
	s.bmu.Lock()
	defer s.bmu.Unlock()
	if s.builders == 0 {
		id, err := s.startProxy(ctx, buildEgressName, slices.Concat(s.spec.Egress, s.spec.BuildEgress))
		if err != nil {
			return err
		}
		s.buildProxy = id
	}
	s.builders++
	return nil
}

// releaseBuildProxy removes the build proxy with the last builder, so
// containers started after the build cannot reach registries.
func (s *box) releaseBuildProxy(ctx context.Context) {
	s.bmu.Lock()
	defer s.bmu.Unlock()
	if s.builders--; s.builders > 0 || s.buildProxy == "" {
		return
	}
	_, err := s.p.api.ContainerRemove(ctx, s.buildProxy, client.ContainerRemoveOptions{Force: true})
	if err != nil && !cerrdefs.IsNotFound(err) {
		// Destroy and Sweep remove it later; the app is still kept off it
		// because only builders are pointed at it.
		s.p.log.WarnContext(ctx, "sandbox: remove build proxy", "run", s.spec.RunID, "error", err.Error())
	}
	s.buildProxy = ""
}

// proxyEnv points c's HTTP clients at the proxy, and lets them reach the
// containers already in the sandbox (and c itself) directly. Start
// dependencies before the containers that call them. Values in c.Env win.
func (s *box) proxyEnv(c sandbox.ContainerSpec, proxyName string) map[string]string {
	direct := []string{"localhost", "127.0.0.1", "::1", c.Name}
	s.cmu.Lock()
	for _, m := range s.containers {
		direct = append(direct, m.name)
	}
	s.cmu.Unlock()
	proxy := "http://" + proxyName + ":" + egressPort
	noProxy := strings.Join(direct, ",")
	env := map[string]string{
		"HTTP_PROXY": proxy, "HTTPS_PROXY": proxy, "http_proxy": proxy, "https_proxy": proxy,
		"NO_PROXY": noProxy, "no_proxy": noProxy,
	}
	for k, v := range c.Env {
		env[k] = v
	}
	return env
}
