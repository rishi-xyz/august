package sandbox

import (
	"fmt"
	"maps"
	"net"
	"regexp"
	"slices"
	"strings"
	"time"
)

// Runtime is the OCI runtime that isolates containers.
type Runtime string

// Runtimes, strongest first.
const (
	// RuntimeGVisor is gVisor's user-space kernel; the default in our cloud.
	RuntimeGVisor Runtime = "runsc"
	// RuntimeRunc is the standard runtime: namespaces and seccomp only.
	RuntimeRunc Runtime = "runc"
)

// GiB is a gibibyte, for limits.
const GiB = 1 << 30

// DefaultLimits caps a whole sandbox unless the plan says otherwise (sandbox.md#limits).
var DefaultLimits = Limits{CPUs: 4, MemoryBytes: 8 * GiB, DiskBytes: 20 * GiB, PIDs: 4096}

// Defaults and bounds of a sandbox's lifetime.
const (
	DefaultTTL = 30 * time.Minute
	MaxTTL     = 6 * time.Hour
)

// Limits are resource caps. A zero field means "no cap of its own": in a
// ContainerSpec, the sandbox's remaining budget applies.
type Limits struct {
	CPUs        float64
	MemoryBytes int64
	DiskBytes   int64
	PIDs        int64
}

// Spec describes a sandbox.
type Spec struct {
	// RunID names the sandbox's resources; lowercase letters, digits and
	// dashes (a UUID fits).
	RunID string
	// Limits caps the sandbox as a whole: the sum over its containers.
	Limits Limits
	// TTL is how long the sandbox may live; Sweep destroys it afterwards.
	TTL time.Duration
	// Egress lists the hosts containers may reach, as "example.com" or
	// "*.example.com". IP addresses are refused, so that link-local
	// metadata endpoints and internal networks can never be allowed.
	Egress []string
	// BuildEgress lists the hosts builder containers may reach on top of
	// Egress; nil means DefaultBuildEgress. App containers never get these.
	BuildEgress []string
	// ScanEgress lists the only hosts scanner containers may reach; nil
	// means DefaultScanEgress. App containers never get these.
	ScanEgress []string
	// AgentEgress lists hosts agent containers may reach on top of Egress:
	// the LLM gateway's (the August API in the cloud, Anthropic's API for
	// a self-hosted run's gateway). Empty means agents use the run's proxy
	// like the app. App containers never get these.
	AgentEgress []string
	// Runtime is the required runtime; empty means the strongest available.
	Runtime Runtime
	// Labels are attached to every resource, for tracing and cleanup.
	Labels map[string]string
}

// HostPattern is what an egress host name must match (ValidateHost also
// refuses IP addresses and names over 253 bytes).
const HostPattern = `^(\*\.)?([a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z]{2,63}$`

var (
	runIDRe = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,62}$`)
	// nameRe is a DNS label: the container's host name on the network.
	nameRe  = regexp.MustCompile(`^[a-z][a-z0-9-]{0,30}[a-z0-9]$`)
	hostRe  = regexp.MustCompile(HostPattern)
	labelRe = regexp.MustCompile(`^[a-z0-9][a-z0-9._/-]{0,127}$`)
)

// ValidName reports whether name can be a container's host name on the
// sandbox network.
func ValidName(name string) bool { return nameRe.MatchString(name) }

// WithDefaults returns s with zero limits and TTL set to the defaults.
func (s Spec) WithDefaults() Spec {
	if s.Limits == (Limits{}) {
		s.Limits = DefaultLimits
	}
	if s.TTL == 0 {
		s.TTL = DefaultTTL
	}
	s.Egress = slices.Clone(s.Egress)
	if s.BuildEgress == nil {
		s.BuildEgress = DefaultBuildEgress
	}
	s.BuildEgress = slices.Clone(s.BuildEgress)
	if s.ScanEgress == nil {
		s.ScanEgress = DefaultScanEgress
	}
	s.ScanEgress = slices.Clone(s.ScanEgress)
	s.AgentEgress = slices.Clone(s.AgentEgress)
	s.Labels = maps.Clone(s.Labels)
	return s
}

// Validate checks a spec after WithDefaults. Errors wrap ErrInvalid.
func (s Spec) Validate() error {
	switch {
	case !runIDRe.MatchString(s.RunID):
		return invalid("run ID %q: use lowercase letters, digits and dashes", s.RunID)
	case s.Limits.CPUs <= 0 || s.Limits.MemoryBytes <= 0 || s.Limits.DiskBytes <= 0 || s.Limits.PIDs <= 0:
		return invalid("sandbox limits must all be positive: %+v", s.Limits)
	case s.TTL <= 0 || s.TTL > MaxTTL:
		return invalid("TTL %s: must be positive and at most %s", s.TTL, MaxTTL)
	case s.Runtime != "" && s.Runtime != RuntimeGVisor && s.Runtime != RuntimeRunc:
		return invalid("unknown runtime %q", s.Runtime)
	}
	for _, h := range slices.Concat(s.Egress, s.BuildEgress, s.ScanEgress, s.AgentEgress) {
		if err := ValidateHost(h); err != nil {
			return err
		}
	}
	for k := range s.Labels {
		if !labelRe.MatchString(k) {
			return invalid("label %q", k)
		}
	}
	return nil
}

// ValidateHost checks one egress allowlist entry.
func ValidateHost(h string) error {
	if net.ParseIP(strings.Trim(h, "[]")) != nil {
		return invalid("egress host %q: IP addresses are not allowed, name a host", h)
	}
	if len(h) > 253 || !hostRe.MatchString(h) {
		return invalid("egress host %q: use a lowercase host name such as api.example.com or *.example.com", h)
	}
	return nil
}

// Role says what a container is for; providers apply different defaults
// (for example, only the egress proxy has a route out).
type Role string

// Roles.
const (
	// RoleApp runs the customer's code: untrusted.
	RoleApp Role = "app"
	// RoleService is a dependency such as a database or a stub.
	RoleService Role = "service"
	// RoleAgent is August's test agent.
	RoleAgent Role = "agent"
	// RoleBuilder builds images from untrusted code (rootless BuildKit,
	// ADR-0009). It gets the build proxy, which also reaches registries.
	RoleBuilder Role = "builder"
	// RoleScanner runs August's security scanners (runner/security) on the
	// checkout or against the app. It gets the scan proxy, which reaches
	// ScanEgress only, never the run's allowlist.
	RoleScanner Role = "scanner"
)

// DefaultBuildEgress are the image and package registries builds may use.
var DefaultBuildEgress = []string{
	// Docker Hub serves blobs from CDNs; these are exact hosts, because a
	// wildcard such as *.r2.cloudflarestorage.com would admit any bucket.
	"registry-1.docker.io", "auth.docker.io", "production.cloudflare.docker.com", "production.cloudfront.docker.com",
	"docker-images-prod.6aa30f8b08e16409b46e0173d6de2f56.r2.cloudflarestorage.com",
	"ghcr.io", "pkg-containers.githubusercontent.com", "quay.io", "cdn01.quay.io", "cdn02.quay.io", "cdn03.quay.io",
	"registry.npmjs.org", "registry.yarnpkg.com", "pypi.org", "files.pythonhosted.org",
	"rubygems.org", "index.rubygems.org", "proxy.golang.org", "sum.golang.org", "storage.googleapis.com",
	"dl-cdn.alpinelinux.org", "deb.debian.org", "security.debian.org", "archive.ubuntu.com", "security.ubuntu.com",
}

// DefaultScanEgress is what scanners may reach: the OSV vulnerability API,
// which osv-scanner sends dependency names and versions to (never code).
var DefaultScanEgress = []string{"api.osv.dev"}

// ContainerSpec describes a container to start.
type ContainerSpec struct {
	// Name is the host name on the sandbox network (a DNS label).
	Name  string
	Role  Role
	Image string
	// Cmd overrides the image's command; Entrypoint its entrypoint.
	Cmd, Entrypoint []string
	Env             map[string]string
	WorkDir         string
	// User runs the container as "uid" or "uid:gid"; empty keeps the image's.
	User string
	// Limits caps the container and reserves that much of the sandbox's
	// budget; a zero field reserves DefaultShare of the sandbox's limit
	// (see Budget).
	Limits Limits
}

// Validate checks a container spec. Errors wrap ErrInvalid.
func (c ContainerSpec) Validate() error {
	switch {
	case !nameRe.MatchString(c.Name):
		return invalid("container name %q: use a DNS label (lowercase letters, digits, dashes)", c.Name)
	case !slices.Contains([]Role{RoleApp, RoleService, RoleAgent, RoleBuilder, RoleScanner}, c.Role):
		return invalid("container %s: unknown role %q", c.Name, c.Role)
	case strings.TrimSpace(c.Image) == "":
		return invalid("container %s: image is required", c.Name)
	case c.Limits.CPUs < 0 || c.Limits.MemoryBytes < 0 || c.Limits.DiskBytes < 0 || c.Limits.PIDs < 0:
		return invalid("container %s: negative limit", c.Name)
	}
	for k := range c.Env {
		if k == "" || strings.ContainsAny(k, "=\x00") {
			return invalid("container %s: environment name %q", c.Name, k)
		}
	}
	return nil
}

func invalid(format string, a ...any) error {
	return fmt.Errorf("%w: %s", ErrInvalid, fmt.Sprintf(format, a...))
}
