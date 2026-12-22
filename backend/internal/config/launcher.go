package config

import (
	"fmt"
	"strings"

	"github.com/august-dev/august/runner/egress"
	"github.com/august-dev/august/runner/upload"
)

// Launcher is how the worker starts cloud runs: a job container on the
// worker's Docker daemon running `august job`, with the Docker socket, the
// run's ID and token and the API's URL, nothing else
// (.docs/03-architecture/sandbox.md#cloud-runs). AUGUST_LAUNCHER=docker;
// unset or "none" means no launcher, and runs stay booting until the
// reaper times them out.
type Launcher struct {
	// JobImage runs `august job` (deploy/images/job). AUGUST_JOB_IMAGE.
	JobImage string
	// RunnerImage and AgentImage are what the job's sandboxes use
	// (deploy/images/runner and deploy/images/agent), of the job's release.
	// AUGUST_RUNNER_IMAGE and AUGUST_AGENT_IMAGE.
	RunnerImage, AgentImage string
	// APIURL is the API's origin as the job container reaches it: https,
	// or http to a loopback host with Network "host" (local).
	// AUGUST_JOB_API_URL.
	APIURL string
	// Network is the job container's Docker network: "bridge" by default;
	// "host" only locally, so that it reaches the API on localhost.
	// AUGUST_JOB_NETWORK.
	Network string
	// DevGateway ("host:port") lets agents reach the LLM gateway on the
	// developer's machine through their egress proxy, although it is
	// private (docker.Options.DevGateway). Local only. AUGUST_DEV_GATEWAY,
	// e.g. host.docker.internal:8080.
	DevGateway string
}

// Launcher kinds (AUGUST_LAUNCHER).
const (
	launcherNone   = "none"
	launcherDocker = "docker"
)

// loadLauncher reads AUGUST_LAUNCHER and the job container's settings.
func loadLauncher(env Environment, getenv func(string) string) (*Launcher, error) {
	switch kind := withDefault(getenv("AUGUST_LAUNCHER"), launcherNone); kind {
	case launcherNone:
		return nil, nil
	case launcherDocker:
	default:
		return nil, fmt.Errorf("%w: AUGUST_LAUNCHER=%q (want none or docker)", ErrInvalid, kind)
	}
	l := &Launcher{
		JobImage:    strings.TrimSpace(getenv("AUGUST_JOB_IMAGE")),
		RunnerImage: strings.TrimSpace(getenv("AUGUST_RUNNER_IMAGE")),
		AgentImage:  strings.TrimSpace(getenv("AUGUST_AGENT_IMAGE")),
		Network:     withDefault(getenv("AUGUST_JOB_NETWORK"), "bridge"),
		DevGateway:  strings.TrimSpace(getenv("AUGUST_DEV_GATEWAY")),
	}
	if l.JobImage == "" || l.RunnerImage == "" || l.AgentImage == "" {
		return nil, fmt.Errorf("%w: AUGUST_LAUNCHER=docker needs AUGUST_JOB_IMAGE, AUGUST_RUNNER_IMAGE and AUGUST_AGENT_IMAGE", ErrInvalid)
	}
	var err error
	if l.APIURL, err = upload.CheckBaseURL(strings.TrimSpace(getenv("AUGUST_JOB_API_URL"))); err != nil {
		return nil, fmt.Errorf("%w: AUGUST_JOB_API_URL: %w", ErrInvalid, err)
	}
	if l.Network == "host" && env != EnvLocal {
		return nil, fmt.Errorf("%w: AUGUST_JOB_NETWORK=host is for local development only: it puts the job next to the host's own services", ErrInvalid)
	}
	if l.DevGateway != "" {
		if env != EnvLocal {
			return nil, fmt.Errorf("%w: AUGUST_DEV_GATEWAY is for local development only", ErrInvalid)
		}
		if err := egress.CheckDevHost(l.DevGateway); err != nil {
			return nil, fmt.Errorf("%w: AUGUST_DEV_GATEWAY: %w", ErrInvalid, err)
		}
	}
	return l, nil
}
