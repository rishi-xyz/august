// Package launch starts cloud runs: the worker's orchestrator.Launcher
// (.docs/03-architecture/sandbox.md#cloud-runs). Each run gets a job
// container on the worker's Docker daemon, running `august job` with the
// Docker socket, the run's ID and token and the API's URL. It gets no
// database URL, no GitHub App key and no provider key: the customer's
// code runs in the sandboxes the job creates, and the job reaches the
// control plane only through the runner API with the run's token.
package launch

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"strconv"
	"strings"
	"syscall"
	"time"

	cerrdefs "github.com/containerd/errdefs"
	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/client"

	"github.com/august-dev/august/backend/internal/config"
	"github.com/august-dev/august/backend/internal/orchestrator"
	"github.com/august-dev/august/backend/internal/store"
	"github.com/august-dev/august/runner/pipeline"
	"github.com/august-dev/august/runner/sandbox/docker"
)

// LabelJob holds the run ID on every job container.
const LabelJob = "dev.august.job"

// jobSocket is where the job finds the Docker socket.
const jobSocket = "/var/run/docker.sock"

// jobLimits bound the job process itself; its sandboxes have their own.
const (
	jobMemory = 1 << 30
	jobPIDs   = 512
	jobCPUs   = 1
)

// Docker is the Launcher for a Docker host.
type Docker struct {
	api    *client.Client
	cfg    config.Launcher
	socket string
	gid    uint32
	log    *slog.Logger
}

var _ orchestrator.Launcher = (*Docker)(nil)

// ErrSocket means the Docker daemon is not on a local unix socket, which
// the job needs to be handed.
var ErrSocket = errors.New("launch: the Docker daemon must be on a local unix socket")

// New connects to the daemon named by DOCKER_HOST (the local socket by
// default). The socket's group is given to each job, so the job runs as a
// non-root user.
func New(ctx context.Context, cfg config.Launcher, log *slog.Logger) (*Docker, error) {
	socket := jobSocket
	if h := os.Getenv("DOCKER_HOST"); h != "" {
		p, ok := strings.CutPrefix(h, "unix://")
		if !ok {
			return nil, ErrSocket
		}
		socket = p
	}
	fi, err := os.Stat(socket) //nolint:gosec // DOCKER_HOST is the operator's own setting
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrSocket, err)
	}
	st, ok := fi.Sys().(*syscall.Stat_t)
	if !ok || fi.Mode()&os.ModeSocket == 0 {
		return nil, fmt.Errorf("%w: %s is not a socket", ErrSocket, socket)
	}
	api, err := client.New(client.FromEnv)
	if err != nil {
		return nil, fmt.Errorf("docker client: %w", err)
	}
	if _, err := api.Ping(ctx, client.PingOptions{}); err != nil {
		_ = api.Close()
		return nil, fmt.Errorf("docker daemon: %w", err)
	}
	return &Docker{api: api, cfg: cfg, socket: socket, gid: st.Gid, log: log}, nil
}

// Close releases the daemon connection.
func (d *Docker) Close() error { return d.api.Close() }

// Name is run's job container.
func Name(run store.Run) string { return "august-job-" + run.ID.String() }

// removeTimeout bounds how long Launch waits for an earlier job to be gone.
const removeTimeout = 30 * time.Second

// remove removes the container called name, if there is one. A job that is
// ending removes itself, and the daemon refuses a second removal until that
// is done, so remove waits for it.
func (d *Docker) remove(ctx context.Context, name string) error {
	ctx, cancel := context.WithTimeout(ctx, removeTimeout)
	defer cancel()
	for {
		_, err := d.api.ContainerRemove(ctx, name, client.ContainerRemoveOptions{Force: true})
		if err == nil || cerrdefs.IsNotFound(err) {
			return nil
		}
		if !cerrdefs.IsConflict(err) {
			return err
		}
		select {
		case <-ctx.Done():
			return err
		case <-time.After(100 * time.Millisecond):
		}
	}
}

// Launch starts run's job with token. A job left from an earlier launch of
// the run is removed first: its token was replaced.
func (d *Docker) Launch(ctx context.Context, run store.Run, token string) error {
	name := Name(run)
	if err := d.remove(ctx, name); err != nil {
		return fmt.Errorf("remove the earlier job: %w", err)
	}
	if err := docker.EnsureImage(ctx, d.api, d.cfg.JobImage); err != nil {
		return err
	}
	env := []string{
		pipeline.EnvRunID + "=" + run.ID.String(), pipeline.EnvRunToken + "=" + token, pipeline.EnvAPIURL + "=" + d.cfg.APIURL,
		pipeline.EnvRunnerImage + "=" + d.cfg.RunnerImage, pipeline.EnvAgentImage + "=" + d.cfg.AgentImage,
		"DOCKER_HOST=unix://" + jobSocket,
	}
	if d.cfg.DevGateway != "" {
		env = append(env, pipeline.EnvDevGateway+"="+d.cfg.DevGateway)
	}
	pids := int64(jobPIDs)
	res, err := d.api.ContainerCreate(ctx, client.ContainerCreateOptions{
		Name: name,
		Config: &container.Config{
			Image: d.cfg.JobImage, Cmd: []string{"job"}, Env: env, User: "65532:65532",
			Labels: map[string]string{LabelJob: run.ID.String()},
		},
		HostConfig: &container.HostConfig{
			// The socket is root on this host: the job is August's own code,
			// and the customer's runs only inside the sandboxes it creates.
			Binds:       []string{d.socket + ":" + jobSocket},
			GroupAdd:    []string{strconv.FormatUint(uint64(d.gid), 10)},
			NetworkMode: container.NetworkMode(d.cfg.Network),
			CapDrop:     []string{"ALL"}, SecurityOpt: []string{"no-new-privileges:true"},
			Init: new(true), AutoRemove: true,
			Resources: container.Resources{NanoCPUs: jobCPUs * 1e9, Memory: jobMemory, MemorySwap: jobMemory, PidsLimit: &pids},
			LogConfig: container.LogConfig{Type: "json-file", Config: map[string]string{"max-size": "10m", "max-file": "1"}},
		},
	})
	if err != nil {
		return fmt.Errorf("create the job: %w", err)
	}
	if _, err := d.api.ContainerStart(ctx, res.ID, client.ContainerStartOptions{}); err != nil {
		_, _ = d.api.ContainerRemove(context.WithoutCancel(ctx), res.ID, client.ContainerRemoveOptions{Force: true})
		return fmt.Errorf("start the job: %w", err)
	}
	d.log.InfoContext(ctx, "job started", "run", run.ID, "container", name)
	return nil
}
