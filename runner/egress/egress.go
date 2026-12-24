// Package egress is the sandbox's only way out: an HTTP forward proxy that
// lets containers reach the hosts on the run's allowlist and nothing else
// (.docs/03-architecture/sandbox.md#networking).
//
// It handles CONNECT (HTTPS and other TLS) and plain-HTTP requests with an
// absolute URL, on ports 80 and 443 only. It resolves names itself and dials
// only public addresses, so an allowed name that resolves to a private,
// loopback or link-local address (the cloud metadata service, the host,
// another sandbox) is refused too. The one exception is DevHost.
package egress

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/august-dev/august/runner/sandbox"
)

// ErrDenied is returned for a destination the policy does not allow.
var ErrDenied = errors.New("egress: destination not allowed")

// DefaultPorts are the destination ports the proxy dials unless told otherwise.
var DefaultPorts = []string{"80", "443"}

// Policy is an allowlist of host names ("api.example.com") and wildcards
// ("*.example.com", which matches any subdomain but not example.com).
type Policy struct {
	exact    map[string]bool
	suffixes []string
}

// NewPolicy validates hosts with sandbox.ValidateHost.
func NewPolicy(hosts []string) (*Policy, error) {
	p := &Policy{exact: map[string]bool{}}
	for _, h := range hosts {
		if err := sandbox.ValidateHost(h); err != nil {
			return nil, err
		}
		if rest, ok := strings.CutPrefix(h, "*"); ok {
			p.suffixes = append(p.suffixes, rest) // ".example.com"
		} else {
			p.exact[h] = true
		}
	}
	return p, nil
}

// Allows reports whether host (no port) is on the allowlist.
func (p *Policy) Allows(host string) bool {
	host = strings.TrimSuffix(strings.ToLower(host), ".")
	if p.exact[host] {
		return true
	}
	for _, s := range p.suffixes {
		if strings.HasSuffix(host, s) && len(host) > len(s) {
			return true
		}
	}
	return false
}

// PublicIP reports whether a is a public unicast address: not private,
// loopback, link-local, shared (CGNAT), benchmarking, documentation or
// otherwise reserved.
func PublicIP(a netip.Addr) bool {
	a = a.Unmap()
	if !a.IsGlobalUnicast() || a.IsPrivate() || a.IsLoopback() || a.IsLinkLocalUnicast() {
		return false
	}
	for _, p := range reserved {
		if p.Contains(a) {
			return false
		}
	}
	return true
}

var reserved = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"),
	netip.MustParsePrefix("100.64.0.0/10"),   // shared address space (CGNAT)
	netip.MustParsePrefix("192.0.0.0/24"),    // IETF protocol assignments
	netip.MustParsePrefix("192.0.2.0/24"),    // documentation
	netip.MustParsePrefix("198.18.0.0/15"),   // benchmarking
	netip.MustParsePrefix("198.51.100.0/24"), // documentation
	netip.MustParsePrefix("203.0.113.0/24"),  // documentation
	netip.MustParsePrefix("240.0.0.0/4"),     // reserved
	netip.MustParsePrefix("64:ff9b::/96"),    // NAT64, which can reach IPv4 private space
	netip.MustParsePrefix("2001:db8::/32"),   // documentation
}

// Proxy is the forward proxy. Its zero value is not usable; set Policy.
type Proxy struct {
	Policy *Policy
	Log    *slog.Logger
	// Lookup resolves a host; nil uses the system resolver.
	Lookup func(ctx context.Context, host string) ([]netip.Addr, error)
	// AllowIP decides which resolved addresses may be dialed; nil means PublicIP.
	AllowIP func(netip.Addr) bool
	// DialTimeout bounds each connection attempt; zero means 10 seconds.
	DialTimeout time.Duration
	// Ports are the destination ports allowed; nil means DefaultPorts.
	Ports []string
	// DevHost ("host:port", CheckDevHost) is one destination dialed although
	// it is private: the control plane's LLM gateway on a developer's
	// machine, or a self-hosted run's own model server
	// (docker.Options.DevGateway). Loopback, link-local (the metadata
	// service) and reserved addresses stay refused. August's cloud never
	// sets it.
	DevHost string

	transport *http.Transport
}

// ServeHTTP proxies one request.
func (x *Proxy) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodConnect {
		x.connect(w, r)
		return
	}
	x.forward(w, r)
}

// connect tunnels a CONNECT request.
func (x *Proxy) connect(w http.ResponseWriter, r *http.Request) {
	up, err := x.Dial(r.Context(), "tcp", r.Host)
	if err != nil {
		x.deny(w, r, r.Host, err)
		return
	}
	defer func() { _ = up.Close() }()
	hj, ok := w.(http.Hijacker)
	if !ok {
		http.Error(w, "egress: tunneling unsupported", http.StatusInternalServerError)
		return
	}
	down, buf, err := hj.Hijack()
	if err != nil {
		return
	}
	defer func() { _ = down.Close() }()
	if _, err := down.Write([]byte("HTTP/1.1 200 Connection established\r\n\r\n")); err != nil {
		return
	}
	done := make(chan struct{}, 2)
	go func() { _, _ = io.Copy(up, buf); closeWrite(up); done <- struct{}{} }()
	go func() { _, _ = io.Copy(down, up); closeWrite(down); done <- struct{}{} }()
	<-done
	<-done
}

// forward relays a plain-HTTP request with an absolute URL.
func (x *Proxy) forward(w http.ResponseWriter, r *http.Request) {
	if r.URL.Scheme != "http" || r.URL.Host == "" {
		http.Error(w, "egress: send an absolute http:// URL, or CONNECT for https", http.StatusBadRequest)
		return
	}
	out := r.Clone(r.Context())
	out.RequestURI = ""
	for _, h := range []string{"Proxy-Connection", "Proxy-Authorization", "Connection", "Keep-Alive", "Te", "Trailer", "Upgrade"} {
		out.Header.Del(h)
	}
	resp, err := x.roundTripper().RoundTrip(out)
	if err != nil {
		x.deny(w, r, r.URL.Host, err)
		return
	}
	defer func() { _ = resp.Body.Close() }()
	for k, vs := range resp.Header {
		for _, v := range vs {
			w.Header().Add(k, v)
		}
	}
	w.WriteHeader(resp.StatusCode)
	_, _ = io.Copy(w, resp.Body)
}

func (x *Proxy) roundTripper() *http.Transport {
	if x.transport == nil {
		x.transport = &http.Transport{Proxy: nil, DialContext: x.Dial, MaxIdleConns: 16, IdleConnTimeout: 30 * time.Second}
	}
	return x.transport
}

// Dial connects to addr ("host:port") if the policy allows it, to the
// first allowed address the host resolves to. Refusals wrap ErrDenied.
func (x *Proxy) Dial(ctx context.Context, network, addr string) (net.Conn, error) {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return nil, fmt.Errorf("%w: %q is not host:port", ErrDenied, addr)
	}
	if x.DevHost != "" && strings.EqualFold(net.JoinHostPort(strings.TrimSuffix(host, "."), port), x.DevHost) {
		return x.dialFirst(ctx, network, host, port, devIP)
	}
	allowed := x.Ports
	if allowed == nil {
		allowed = DefaultPorts
	}
	if !slices.Contains(allowed, port) {
		return nil, fmt.Errorf("%w: port %s (allowed: %s)", ErrDenied, port, strings.Join(allowed, ", "))
	}
	if !x.Policy.Allows(host) {
		return nil, fmt.Errorf("%w: %s is not on the allowlist", ErrDenied, host)
	}
	allow := x.AllowIP
	if allow == nil {
		allow = PublicIP
	}
	return x.dialFirst(ctx, network, host, port, allow)
}

// dialFirst resolves host and dials port on the first address allow
// accepts.
func (x *Proxy) dialFirst(ctx context.Context, network, host, port string, allow func(netip.Addr) bool) (net.Conn, error) {
	addrs, err := x.lookup(ctx, host)
	if err != nil {
		return nil, fmt.Errorf("egress: resolve %s: %w", host, err)
	}
	timeout := x.DialTimeout
	if timeout == 0 {
		timeout = 10 * time.Second
	}
	d := net.Dialer{Timeout: timeout}
	for _, a := range addrs {
		if allow(a) {
			return d.DialContext(ctx, network, net.JoinHostPort(a.Unmap().String(), port))
		}
	}
	return nil, fmt.Errorf("%w: %s resolves only to non-public addresses %v", ErrDenied, host, addrs)
}

// devIP is what DevHost may resolve to: a public or private address, never
// loopback, link-local or reserved.
func devIP(a netip.Addr) bool {
	a = a.Unmap()
	return PublicIP(a) || a.IsPrivate()
}

// CheckDevHost reports whether s is a DevHost: a host name (no wildcard,
// no IP address) and a port.
func CheckDevHost(s string) error {
	host, port, err := net.SplitHostPort(s)
	if err != nil {
		return fmt.Errorf("dev host %q: want host:port", s)
	}
	if n, err := strconv.Atoi(port); err != nil || n < 1 || n > 65535 {
		return fmt.Errorf("dev host %q: the port must be 1-65535", s)
	}
	if strings.HasPrefix(host, "*") {
		return fmt.Errorf("dev host %q: name one host, not a wildcard", s)
	}
	return sandbox.ValidateHost(host)
}

func (x *Proxy) lookup(ctx context.Context, host string) ([]netip.Addr, error) {
	if x.Lookup != nil {
		return x.Lookup(ctx, host)
	}
	return net.DefaultResolver.LookupNetIP(ctx, "ip", host)
}

func (x *Proxy) deny(w http.ResponseWriter, r *http.Request, dest string, err error) {
	code := http.StatusBadGateway
	if errors.Is(err, ErrDenied) {
		code = http.StatusForbidden
	}
	if x.Log != nil {
		x.Log.InfoContext(r.Context(), "egress refused", "dest", dest, "method", r.Method, "error", err.Error())
	}
	http.Error(w, err.Error(), code)
}

func closeWrite(c net.Conn) {
	if cw, ok := c.(interface{ CloseWrite() error }); ok {
		_ = cw.CloseWrite()
	}
}
