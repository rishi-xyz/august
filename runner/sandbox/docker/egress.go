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
	// scanEgressName is the scan proxy's, which reaches Spec.ScanEgress only.
	scanEgressName = "egress-scan"
	// agentEgressName is the agent proxy's, which also reaches the LLM
	// gateway's host (Spec.AgentEgress).
	agentEgressName = "egress-agent"
	egressPort      = "3128"
	// devHostAlias lets an agent proxy with Options.DevGateway reach the
	// Docker host by name.
	devHostAlias = "host.docker.internal:host-gateway"
)

// egressLimits are a proxy's own, outside the run's budget: it is August's
// overhead, not the customer's.
var egressLimits = sandbox.Limits{CPUs: 0.5, MemoryBytes: 128 << 20, PIDs: 64}

// startProxy starts an egress proxy allowing hosts, on the sandbox's second
// network, which has a route out, joined to the sandbox network under name.
// Only proxies are on that network, and they dial only allowlisted, public
// destinations.
func (s *box) startProxy(ctx context.Context, name string, hosts []string) (string, error) {
	if s.p.egressImage == "" {
		return "", fmt.Errorf("%w: egress needs Options.EgressImage", sandbox.ErrUnavailable)
	}
	out := s.network + "-out"
	c := sandbox.ContainerSpec{
		Name: name, Role: sandbox.RoleService, Image: s.p.egressImage, User: "65532:65532",
		Cmd: []string{"egress", "-listen", ":" + egressPort, "-allow", strings.Join(hosts, ",")},
	}
	at := placement{networks: []string{out, s.network}, readOnly: true}
	if name == agentEgressName && s.p.devGateway != "" {
		c.Cmd = append(c.Cmd, "-dev-allow", s.p.devGateway)
		at.extraHosts = []string{devHostAlias}
	}
	return s.create(ctx, c, egressLimits, at)
}

// sideProxyName is the proxy of each role that has one of its own, shared
// by the role's containers and living only while one of them does. Agents
// have one only when the spec has AgentEgress (sideProxyOf).
var sideProxyName = map[sandbox.Role]string{
	sandbox.RoleBuilder: buildEgressName, sandbox.RoleScanner: scanEgressName, sandbox.RoleAgent: agentEgressName,
}

// sideProxyOf is the side proxy role's containers use, if any.
func (s *box) sideProxyOf(role sandbox.Role) (string, bool) {
	if role == sandbox.RoleAgent && len(s.spec.AgentEgress) == 0 {
		return "", false
	}
	name, ok := sideProxyName[role]
	return name, ok
}

// sideProxy is a running proxy of a role and how many containers use it.
type sideProxy struct {
	id    string
	users int
}

// sideHosts is what role's proxy allows: builders reach registries and the
// run's allowlist; agents the run's allowlist and the LLM gateway; scanners
// reach their own few hosts and nothing else.
func (s *box) sideHosts(role sandbox.Role) []string {
	switch role {
	case sandbox.RoleBuilder:
		return slices.Concat(s.spec.Egress, s.spec.BuildEgress)
	case sandbox.RoleAgent:
		return slices.Concat(s.spec.Egress, s.spec.AgentEgress)
	default:
		return s.spec.ScanEgress
	}
}

// acquireProxy starts role's proxy for its first container.
func (s *box) acquireProxy(ctx context.Context, role sandbox.Role) error {
	s.bmu.Lock()
	defer s.bmu.Unlock()
	sp := s.side[role]
	if sp == nil {
		id, err := s.startProxy(ctx, sideProxyName[role], s.sideHosts(role))
		if err != nil {
			return err
		}
		sp = &sideProxy{id: id}
		if s.side == nil {
			s.side = map[sandbox.Role]*sideProxy{}
		}
		s.side[role] = sp
	}
	sp.users++
	return nil
}

// releaseProxy removes role's proxy with its last container, so containers
// started afterwards cannot reach its hosts (registries, after the build).
func (s *box) releaseProxy(ctx context.Context, role sandbox.Role) {
	s.bmu.Lock()
	defer s.bmu.Unlock()
	sp := s.side[role]
	if sp == nil {
		return
	}
	if sp.users--; sp.users > 0 {
		return
	}
	delete(s.side, role)
	_, err := s.p.api.ContainerRemove(ctx, sp.id, client.ContainerRemoveOptions{Force: true})
	if err != nil && !cerrdefs.IsNotFound(err) {
		// Destroy and Sweep remove it later; the app is still kept off it
		// because only the role's containers are pointed at it.
		s.p.log.WarnContext(ctx, "sandbox: remove proxy", "run", s.spec.RunID, "proxy", sideProxyName[role], "error", err.Error())
	}
}

// proxyEnv points c's HTTP clients at the proxy, and lets them reach the
// containers already in the sandbox (and c itself) directly. Start
// dependencies before the containers that call them. Values in c.Env win.
func (s *box) proxyEnv(c sandbox.ContainerSpec, proxyName string) map[string]string {
	direct := append([]string{"localhost", "127.0.0.1", "::1"}, hostNames(c.Name)...)
	s.cmu.Lock()
	for _, m := range s.containers {
		direct = append(direct, hostNames(m.name)...)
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
