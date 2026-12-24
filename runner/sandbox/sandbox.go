// Package sandbox runs one test run's containers in an isolated, throwaway
// environment. Callers use only the Provider and Sandbox interfaces, so the
// Docker, self-hosted and (later) Firecracker providers are interchangeable
// (ADR-0005, .docs/03-architecture/sandbox.md).
//
// Every sandbox gets a private network with no route out: egress is denied
// except to Spec.Egress hosts, through the provider's filtering proxy.
// Everything is destroyed with the sandbox, or by Sweep once its TTL passes.
package sandbox

import (
	"context"
	"errors"
	"io"
	"time"
)

// Errors shared by every provider.
var (
	// ErrInvalid wraps a spec that fails validation.
	ErrInvalid = errors.New("sandbox: invalid spec")
	// ErrDestroyed is returned by operations on a destroyed sandbox.
	ErrDestroyed = errors.New("sandbox: destroyed")
	// ErrOverBudget means a container would exceed the sandbox's limits.
	ErrOverBudget = errors.New("sandbox: over resource budget")
	// ErrUnavailable means the provider cannot run sandboxes here (for
	// example, no Docker daemon).
	ErrUnavailable = errors.New("sandbox: provider unavailable")
	// ErrCapacity means the host has no room for another sandbox right
	// now (for example, Docker ran out of network address pools). Nothing
	// ran; retry later.
	ErrCapacity = errors.New("sandbox: host at capacity")
)

// Provider creates isolated environments, one per run.
type Provider interface {
	// Name identifies the provider ("docker", "selfhosted").
	Name() string
	// Create makes an empty sandbox: its network and budget, no containers.
	Create(ctx context.Context, spec Spec) (Sandbox, error)
	// Sweep destroys sandboxes past their TTL, including those of a runner
	// that crashed, and returns how many it destroyed.
	Sweep(ctx context.Context) (int, error)
}

// Sandbox is one run's isolated environment. Its methods are safe for
// concurrent use.
type Sandbox interface {
	// ID is the provider's identifier for the sandbox.
	ID() string
	// Runtime is the isolation runtime in use, which may be weaker than
	// requested when the spec allowed a fallback.
	Runtime() Runtime
	// Start launches a container on the sandbox network, reachable from
	// the others by its name.
	Start(ctx context.Context, c ContainerSpec) (Container, error)
	// Exec runs a command in a running container and waits for it.
	Exec(ctx context.Context, c Container, e ExecSpec) (ExecResult, error)
	// CopyIn extracts a tar stream into dir inside the container.
	CopyIn(ctx context.Context, c Container, dir string, tar io.Reader) error
	// CopyOut returns a tar stream of path inside the container.
	CopyOut(ctx context.Context, c Container, path string) (io.ReadCloser, error)
	// Wait blocks until the container's main process exits and returns
	// its exit code. It does not block Destroy, which ends it with an
	// error.
	Wait(ctx context.Context, c Container) (int, error)
	// Logs streams the container's combined output so far.
	Logs(ctx context.Context, c Container) (io.ReadCloser, error)
	// Remove stops and deletes a container and returns its share of the
	// budget. Removing the last builder also removes the build proxy.
	Remove(ctx context.Context, c Container) error
	// LoadImage loads an image tarball (docker save or OCI layout, one
	// image) built in the sandbox, and returns a sandbox-scoped reference
	// to start containers from. The tarball is untrusted: names inside it
	// are ignored, and it may be at most the sandbox's disk limit.
	LoadImage(ctx context.Context, tar io.Reader) (string, error)
	// Destroy removes every container, volume and network of the sandbox.
	// It is idempotent; other methods return ErrDestroyed afterwards.
	Destroy(ctx context.Context) error
}

// Container is a started container.
type Container struct {
	// ID is the provider's identifier.
	ID string
	// Name is the container's host name on the sandbox network.
	Name string
}

// Host is the name a browser reaches c by: see BrowserHost.
func (c Container) Host() string { return BrowserHost(c.Name) }

// BrowserHost is a container's second host name on the sandbox network.
// Chromium turns http into https for whole top-level domains, "app", "web"
// and "dev" among them, and so for containers with those names. It leaves
// "test" alone, and no host outside can have a name in it (RFC 6761).
func BrowserHost(name string) string { return name + ".test" }

// ExecSpec is a command to run in a container.
type ExecSpec struct {
	Cmd     []string
	Env     map[string]string
	WorkDir string
	// User overrides the container's user ("uid" or "uid:gid").
	User string
	// Stdin, when set, is copied to the command's standard input.
	Stdin io.Reader
	// Stdout and Stderr receive output; nil discards it.
	Stdout, Stderr io.Writer
	// Timeout bounds the command; zero means the context's deadline only.
	Timeout time.Duration
}

// ExecResult is how a command ended.
type ExecResult struct {
	ExitCode int
	// TimedOut is set when ExecSpec.Timeout killed the command.
	TimedOut bool
}
