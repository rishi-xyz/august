package docker

import (
	"context"
	"fmt"
	"strings"

	"github.com/moby/moby/client"

	"github.com/august-dev/august/runner/sandbox"
)

const (
	// egressName is the proxy's host name on the sandbox network.
	egressName = "egress"
	egressPort = "3128"
)

// egressLimits are the proxy's own, outside the run's budget: it is
// August's overhead, not the customer's.
var egressLimits = sandbox.Limits{CPUs: 0.5, MemoryBytes: 128 << 20, PIDs: 64}

// startEgress starts the egress proxy on a second network that has a route
// out, joined to the sandbox network as "egress". Nothing else is on that
// network, and the proxy dials only allowlisted, public destinations.
func (s *box) startEgress(ctx context.Context) error {
	out := s.network + "-out"
	if _, err := s.p.api.NetworkCreate(ctx, out, client.NetworkCreateOptions{Driver: "bridge", Labels: s.labels}); err != nil {
		return fmt.Errorf("sandbox %s: create egress network: %w", s.spec.RunID, err)
	}
	c := sandbox.ContainerSpec{
		Name: egressName, Role: sandbox.RoleService, Image: s.p.egressImage, User: "65532:65532",
		Cmd: []string{"egress", "-listen", ":" + egressPort, "-allow", strings.Join(s.spec.Egress, ",")},
	}
	if _, err := s.create(ctx, c, egressLimits, placement{networks: []string{out, s.network}, readOnly: true}); err != nil {
		return err
	}
	return nil
}

// proxyEnv points c's HTTP clients at the egress proxy, and lets them reach
// the containers already in the sandbox (and c itself) directly. Start
// dependencies before the containers that call them. Values in c.Env win.
func (s *box) proxyEnv(c sandbox.ContainerSpec) map[string]string {
	direct := []string{"localhost", "127.0.0.1", "::1", c.Name}
	s.cmu.Lock()
	for _, name := range s.containers {
		direct = append(direct, name)
	}
	s.cmu.Unlock()
	proxy := "http://" + egressName + ":" + egressPort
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
