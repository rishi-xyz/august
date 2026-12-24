package docker

import (
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"sync"
	"time"

	cerrdefs "github.com/containerd/errdefs"
	"github.com/moby/moby/api/pkg/stdcopy"
	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/api/types/network"
	"github.com/moby/moby/client"

	"github.com/august-dev/august/runner/sandbox"
)

// capabilities is what a container keeps after dropping all: enough for
// databases and apps that drop root, not enough to change the network or
// the kernel.
var capabilities = []string{"CHOWN", "DAC_OVERRIDE", "FOWNER", "FSETID", "KILL", "SETGID", "SETUID", "NET_BIND_SERVICE"}

// box is one Docker sandbox. Operations hold mu for reading; Destroy holds
// it for writing, so nothing starts in a sandbox being destroyed. cmu
// guards containers, which concurrent Starts add to.
type box struct {
	p       *Provider
	spec    sandbox.Spec
	runtime sandbox.Runtime
	budget  *sandbox.Budget
	network string
	labels  map[string]string

	mu         sync.RWMutex
	destroyed  bool
	cmu        sync.Mutex
	containers map[string]member // by container ID
	images     int               // images loaded so far, for naming

	// bmu serializes starts and removals of the roles with a proxy of
	// their own (builders, scanners), which share it.
	bmu  sync.Mutex
	side map[sandbox.Role]*sideProxy
}

// member is a container of the sandbox.
type member struct {
	name string
	role sandbox.Role
}

var _ sandbox.Sandbox = (*box)(nil)

func (s *box) ID() string               { return s.spec.RunID }
func (s *box) Runtime() sandbox.Runtime { return s.runtime }

// use read-locks the sandbox for one operation on c, which must be one of
// its containers; the caller must call the returned unlock.
func (s *box) use(c *sandbox.Container) (unlock func(), err error) {
	s.mu.RLock()
	if s.destroyed {
		s.mu.RUnlock()
		return nil, sandbox.ErrDestroyed
	}
	if c != nil && !s.has(c.ID) {
		s.mu.RUnlock()
		return nil, fmt.Errorf("%w: container %q is not in sandbox %s", sandbox.ErrInvalid, c.Name, s.spec.RunID)
	}
	return s.mu.RUnlock, nil
}

func (s *box) has(id string) bool {
	s.cmu.Lock()
	defer s.cmu.Unlock()
	_, ok := s.containers[id]
	return ok
}

// Start creates and starts a container within the sandbox's budget.
func (s *box) Start(ctx context.Context, c sandbox.ContainerSpec) (sandbox.Container, error) {
	if err := c.Validate(); err != nil {
		return sandbox.Container{}, err
	}
	if err := checkImageRef(c.Image, imageRepo(s.spec.RunID)); err != nil {
		return sandbox.Container{}, err
	}
	unlock, err := s.use(nil)
	if err != nil {
		return sandbox.Container{}, err
	}
	defer unlock()
	lim, err := s.budget.Reserve(c.Name, c.Limits)
	if err != nil {
		return sandbox.Container{}, err
	}
	id, err := s.startMember(ctx, c, lim)
	if err != nil {
		s.budget.Release(c.Name)
		return sandbox.Container{}, err
	}
	s.cmu.Lock()
	s.containers[id] = member{name: c.Name, role: c.Role}
	s.cmu.Unlock()
	return sandbox.Container{ID: id, Name: c.Name}, nil
}

// startMember points c at its proxy, if it has one, and starts it. A
// builder uses the build proxy, started with the first builder.
func (s *box) startMember(ctx context.Context, c sandbox.ContainerSpec, lim sandbox.Limits) (string, error) {
	proxy, side := s.sideProxyOf(c.Role)
	switch {
	case side:
		if err := s.acquireProxy(ctx, c.Role); err != nil {
			return "", err
		}
	case len(s.spec.Egress) > 0:
		proxy = egressName
	}
	if proxy != "" {
		c.Env = s.proxyEnv(c, proxy)
	}
	id, err := s.create(ctx, c, lim, placement{networks: []string{s.network}})
	if err != nil && side {
		s.releaseProxy(context.WithoutCancel(ctx), c.Role)
	}
	return id, err
}

// Remove deletes one container and returns its budget.
func (s *box) Remove(ctx context.Context, c sandbox.Container) error {
	unlock, err := s.use(&c)
	if err != nil {
		return err
	}
	defer unlock()
	if _, err := s.p.api.ContainerRemove(ctx, c.ID, client.ContainerRemoveOptions{Force: true, RemoveVolumes: true}); err != nil && !cerrdefs.IsNotFound(err) {
		return fmt.Errorf("sandbox %s: remove %s: %w", s.spec.RunID, c.Name, err)
	}
	s.cmu.Lock()
	m := s.containers[c.ID]
	delete(s.containers, c.ID)
	s.cmu.Unlock()
	s.budget.Release(m.name)
	if _, side := s.sideProxyOf(m.role); side {
		s.releaseProxy(ctx, m.role)
	}
	return nil
}

// placement says where a container goes: networks[0] is its main network,
// and it joins the rest before it starts.
type placement struct {
	networks []string
	readOnly bool
	// extraHosts are /etc/hosts entries ("name:address").
	extraHosts []string
}

func (s *box) create(ctx context.Context, c sandbox.ContainerSpec, lim sandbox.Limits, at placement) (string, error) {
	if err := s.p.ensureImage(ctx, c.Image); err != nil {
		return "", err
	}
	pids := lim.PIDs
	capAdd, secOpt := capabilities, []string{"no-new-privileges:true"}
	if c.Role == sandbox.RoleBuilder {
		// Rootless BuildKit's newuidmap is setuid and its user namespaces
		// need unconfined seccomp and AppArmor (ADR-0009).
		capAdd, secOpt = []string{"SETUID", "SETGID"}, []string{"seccomp=unconfined", "apparmor=unconfined"}
	}
	res, err := s.p.api.ContainerCreate(ctx, client.ContainerCreateOptions{
		Name: s.network + "-" + c.Name,
		Config: &container.Config{
			Image: c.Image, Cmd: c.Cmd, Entrypoint: c.Entrypoint, Env: envList(c.Env),
			WorkingDir: c.WorkDir, User: c.User, Hostname: c.Name, Labels: s.labels,
		},
		HostConfig: &container.HostConfig{
			Runtime: string(s.runtime), NetworkMode: container.NetworkMode(at.networks[0]), ReadonlyRootfs: at.readOnly,
			ExtraHosts: at.extraHosts,
			CapDrop:    []string{"ALL"}, CapAdd: capAdd, SecurityOpt: secOpt,
			Init: new(true),
			// DiskBytes is not enforced yet: Docker's size option needs overlay2 on xfs with pquota (sandbox.md).
			Resources: container.Resources{
				NanoCPUs: int64(lim.CPUs * 1e9), Memory: lim.MemoryBytes, MemorySwap: lim.MemoryBytes, PidsLimit: &pids,
			},
			LogConfig: container.LogConfig{Type: "json-file", Config: map[string]string{"max-size": "10m", "max-file": "1"}},
		},
		NetworkingConfig: &network.NetworkingConfig{EndpointsConfig: map[string]*network.EndpointSettings{
			at.networks[0]: {Aliases: hostNames(c.Name)},
		}},
	})
	if err != nil {
		return "", fmt.Errorf("sandbox %s: create %s: %w", s.spec.RunID, c.Name, err)
	}
	if err := s.start(ctx, res.ID, c.Name, at.networks[1:]); err != nil {
		_, _ = s.p.api.ContainerRemove(context.WithoutCancel(ctx), res.ID, client.ContainerRemoveOptions{Force: true, RemoveVolumes: true})
		return "", fmt.Errorf("sandbox %s: start %s: %w", s.spec.RunID, c.Name, err)
	}
	return res.ID, nil
}

// hostNames are the names a container answers to on its networks.
func hostNames(name string) []string { return []string{name, sandbox.BrowserHost(name)} }

// start joins the container to more networks, then starts it.
func (s *box) start(ctx context.Context, id, name string, more []string) error {
	for _, n := range more {
		if _, err := s.p.api.NetworkConnect(ctx, n, client.NetworkConnectOptions{
			Container: id, EndpointConfig: &network.EndpointSettings{Aliases: hostNames(name)},
		}); err != nil {
			return err
		}
	}
	_, err := s.p.api.ContainerStart(ctx, id, client.ContainerStartOptions{})
	return err
}

// ensureImage pulls ref unless the daemon has it.
func (p *Provider) ensureImage(ctx context.Context, ref string) error {
	return EnsureImage(ctx, p.api, ref)
}

// EnsureImage pulls ref unless the daemon api talks to has it.
func EnsureImage(ctx context.Context, api client.APIClient, ref string) error {
	_, err := api.ImageInspect(ctx, ref)
	if err == nil {
		return nil
	}
	if !cerrdefs.IsNotFound(err) {
		return fmt.Errorf("inspect image %s: %w", ref, err)
	}
	pull, err := api.ImagePull(ctx, ref, client.ImagePullOptions{})
	if err != nil {
		return fmt.Errorf("pull image %s: %w", ref, err)
	}
	defer func() { _ = pull.Close() }()
	if err := pull.Wait(ctx); err != nil {
		return fmt.Errorf("pull image %s: %w", ref, err)
	}
	return nil
}

// Exec runs a command and waits for it. When e.Timeout passes, the result
// has TimedOut set; Docker cannot kill an exec, so the process may run on
// until the sandbox is destroyed.
func (s *box) Exec(ctx context.Context, c sandbox.Container, e sandbox.ExecSpec) (sandbox.ExecResult, error) {
	unlock, err := s.use(&c)
	if err != nil {
		return sandbox.ExecResult{}, err
	}
	defer unlock()
	run := ctx
	if e.Timeout > 0 {
		var cancel context.CancelFunc
		run, cancel = context.WithTimeout(ctx, e.Timeout)
		defer cancel()
	}
	created, err := s.p.api.ExecCreate(run, c.ID, client.ExecCreateOptions{
		Cmd: e.Cmd, Env: envList(e.Env), WorkingDir: e.WorkDir, User: e.User,
		AttachStdin: e.Stdin != nil, AttachStdout: true, AttachStderr: true,
	})
	if err != nil {
		return sandbox.ExecResult{}, fmt.Errorf("exec in %s: %w", c.Name, err)
	}
	att, err := s.p.api.ExecAttach(run, created.ID, client.ExecAttachOptions{})
	if err != nil {
		return sandbox.ExecResult{}, fmt.Errorf("exec in %s: %w", c.Name, err)
	}
	defer att.Close()
	if e.Stdin != nil {
		go func() {
			_, _ = io.Copy(att.Conn, e.Stdin)
			_ = att.CloseWrite()
		}()
	}
	done := make(chan error, 1)
	go func() {
		_, err := stdcopy.StdCopy(orDiscard(e.Stdout), orDiscard(e.Stderr), att.Reader)
		done <- err
	}()
	select {
	case err := <-done:
		if err != nil {
			return sandbox.ExecResult{}, fmt.Errorf("exec in %s: read output: %w", c.Name, err)
		}
	case <-run.Done():
		att.Close()
		if ctx.Err() != nil {
			return sandbox.ExecResult{}, ctx.Err()
		}
		return sandbox.ExecResult{ExitCode: -1, TimedOut: true}, nil
	}
	return s.p.exitCode(ctx, created.ID)
}

// exitCode waits briefly for an exec whose output has ended to be reaped.
func (p *Provider) exitCode(ctx context.Context, execID string) (sandbox.ExecResult, error) {
	for range 50 {
		ins, err := p.api.ExecInspect(ctx, execID, client.ExecInspectOptions{})
		if err != nil {
			return sandbox.ExecResult{}, fmt.Errorf("inspect exec: %w", err)
		}
		if !ins.Running {
			return sandbox.ExecResult{ExitCode: ins.ExitCode}, nil
		}
		select {
		case <-ctx.Done():
			return sandbox.ExecResult{}, ctx.Err()
		case <-time.After(20 * time.Millisecond):
		}
	}
	return sandbox.ExecResult{}, errors.New("exec: output ended but the process is still running")
}

// CopyIn extracts the tar stream into dir.
func (s *box) CopyIn(ctx context.Context, c sandbox.Container, dir string, tar io.Reader) error {
	unlock, err := s.use(&c)
	if err != nil {
		return err
	}
	defer unlock()
	if _, err := s.p.api.CopyToContainer(ctx, c.ID, client.CopyToContainerOptions{DestinationPath: dir, Content: tar}); err != nil {
		return fmt.Errorf("copy into %s:%s: %w", c.Name, dir, err)
	}
	return nil
}

// CopyOut returns path as a tar stream.
func (s *box) CopyOut(ctx context.Context, c sandbox.Container, path string) (io.ReadCloser, error) {
	unlock, err := s.use(&c)
	if err != nil {
		return nil, err
	}
	defer unlock()
	res, err := s.p.api.CopyFromContainer(ctx, c.ID, client.CopyFromContainerOptions{SourcePath: path})
	if err != nil {
		return nil, fmt.Errorf("copy out of %s:%s: %w", c.Name, path, err)
	}
	return res.Content, nil
}

// Logs returns the container's stdout and stderr so far, interleaved.
// Wait implements sandbox.Sandbox. The sandbox lock is released before
// waiting, so Destroy can end the wait.
func (s *box) Wait(ctx context.Context, c sandbox.Container) (int, error) {
	unlock, err := s.use(&c)
	if err != nil {
		return 0, err
	}
	unlock()
	res := s.p.api.ContainerWait(ctx, c.ID, client.ContainerWaitOptions{Condition: container.WaitConditionNotRunning})
	select {
	case r := <-res.Result:
		if r.Error != nil && r.Error.Message != "" {
			return 0, fmt.Errorf("wait for %s: %s", c.Name, r.Error.Message)
		}
		return int(r.StatusCode), nil
	case err := <-res.Error:
		return 0, fmt.Errorf("wait for %s: %w", c.Name, err)
	}
}

func (s *box) Logs(ctx context.Context, c sandbox.Container) (io.ReadCloser, error) {
	unlock, err := s.use(&c)
	if err != nil {
		return nil, err
	}
	defer unlock()
	raw, err := s.p.api.ContainerLogs(ctx, c.ID, client.ContainerLogsOptions{ShowStdout: true, ShowStderr: true})
	if err != nil {
		return nil, fmt.Errorf("logs of %s: %w", c.Name, err)
	}
	r, w := io.Pipe()
	go func() {
		_, err := stdcopy.StdCopy(w, w, raw)
		_ = raw.Close()
		w.CloseWithError(err)
	}()
	return r, nil
}

// Destroy removes the sandbox's containers and network.
func (s *box) Destroy(ctx context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.destroyed {
		return nil
	}
	if err := s.p.destroy(ctx, s.spec.RunID); err != nil {
		return err
	}
	s.destroyed = true
	for _, m := range s.containers {
		s.budget.Release(m.name)
	}
	clear(s.containers)
	return nil
}

// envList turns env into Docker's sorted KEY=value form.
func envList(env map[string]string) []string {
	out := make([]string, 0, len(env))
	for k, v := range env {
		out = append(out, k+"="+v)
	}
	slices.Sort(out)
	return out
}

func orDiscard(w io.Writer) io.Writer {
	if w == nil {
		return io.Discard
	}
	return w
}
