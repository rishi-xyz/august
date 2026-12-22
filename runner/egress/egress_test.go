package egress

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestPolicy(t *testing.T) {
	t.Parallel()
	p, err := NewPolicy([]string{"api.stripe.com", "*.example.com"})
	if err != nil {
		t.Fatal(err)
	}
	for host, want := range map[string]bool{
		"api.stripe.com": true, "API.Stripe.com.": true, "stripe.com": false, "evil-api.stripe.com": false,
		"a.example.com": true, "a.b.example.com": true, "example.com": false, "badexample.com": false,
		"1.1.1.1": false, "": false,
	} {
		if got := p.Allows(host); got != want {
			t.Errorf("Allows(%q) = %v, want %v", host, got, want)
		}
	}
	if _, err := NewPolicy([]string{"10.0.0.1"}); err == nil {
		t.Error("NewPolicy accepted an IP address")
	}
}

func TestPublicIP(t *testing.T) {
	t.Parallel()
	for addr, want := range map[string]bool{
		"1.1.1.1": true, "2606:4700:4700::1111": true,
		"169.254.169.254": false, "10.1.2.3": false, "172.17.0.1": false, "192.168.1.1": false, "127.0.0.1": false,
		"100.100.100.200": false, "0.0.0.0": false, "::1": false, "fe80::1": false, "fd00::1": false,
		"::ffff:169.254.169.254": false, "64:ff9b::a9fe:a9fe": false, "224.0.0.1": false,
	} {
		if got := PublicIP(netip.MustParseAddr(addr)); got != want {
			t.Errorf("PublicIP(%s) = %v, want %v", addr, got, want)
		}
	}
}

// fakeDNS points every name at addr, except names in private, which resolve
// to the metadata address.
func fakeDNS(addr netip.Addr, private ...string) func(context.Context, string) ([]netip.Addr, error) {
	return func(_ context.Context, host string) ([]netip.Addr, error) {
		for _, p := range private {
			if host == p {
				return []netip.Addr{netip.MustParseAddr("169.254.169.254")}, nil
			}
		}
		return []netip.Addr{addr}, nil
	}
}

// startProxy serves a proxy whose allowlist is hosts and whose upstream for
// every name is the test server on 127.0.0.1:port, which it may dial.
func startProxy(t *testing.T, port string, hosts ...string) *url.URL {
	t.Helper()
	p, err := NewPolicy(hosts)
	if err != nil {
		t.Fatal(err)
	}
	loop := netip.MustParseAddr("127.0.0.1")
	x := &Proxy{
		Policy: p, Lookup: fakeDNS(loop, "rebind.example.com"), Ports: []string{"80", "443", port},
		AllowIP: func(a netip.Addr) bool { return a == loop || PublicIP(a) },
	}
	srv := httptest.NewServer(x)
	t.Cleanup(srv.Close)
	u, _ := url.Parse(srv.URL)
	return u
}

func TestProxy(t *testing.T) {
	t.Parallel()
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = fmt.Fprintf(w, "hello %s", r.Host)
	}))
	defer upstream.Close()
	_, port, _ := net.SplitHostPort(strings.TrimPrefix(upstream.URL, "http://"))
	proxy := startProxy(t, port, "api.example.com", "*.allowed.dev", "rebind.example.com")
	client := &http.Client{Transport: &http.Transport{Proxy: http.ProxyURL(proxy)}}

	get := func(host string) (int, string) {
		resp, err := client.Get("http://" + host + ":" + port + "/")
		if err != nil {
			t.Fatalf("GET %s: %v", host, err)
		}
		defer func() { _ = resp.Body.Close() }()
		b, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, string(b)
	}
	if code, body := get("api.example.com"); code != 200 || body != "hello api.example.com:"+port {
		t.Errorf("allowed host: %d %q", code, body)
	}
	if code, _ := get("x.allowed.dev"); code != 200 {
		t.Errorf("wildcard host: %d", code)
	}
	for _, host := range []string{"other.example.com", "127.0.0.1", "rebind.example.com"} {
		if code, _ := get(host); code != http.StatusForbidden {
			t.Errorf("GET via %s: %d, want 403", host, code)
		}
	}

	// CONNECT tunnels to an allowed host, and is refused elsewhere.
	if code, body := connect(t, proxy, "api.example.com:"+port); code != 200 || !strings.HasPrefix(body, "HTTP/1.1 200") {
		t.Errorf("CONNECT allowed: %d %q", code, body)
	}
	for _, dest := range []string{"evil.com:" + port, "api.example.com:22", "rebind.example.com:" + port, "169.254.169.254:80"} {
		if code, _ := connect(t, proxy, dest); code != http.StatusForbidden {
			t.Errorf("CONNECT %s: %d, want 403", dest, code)
		}
	}
}

// connect opens a tunnel to dest and, if it is established, sends one GET
// through it; it returns the CONNECT status and the tunneled response.
func connect(t *testing.T, proxy *url.URL, dest string) (int, string) {
	t.Helper()
	conn, err := net.Dial("tcp", proxy.Host)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close() }()
	_, _ = fmt.Fprintf(conn, "CONNECT %s HTTP/1.1\r\nHost: %s\r\n\r\n", dest, dest)
	br := bufio.NewReader(conn)
	resp, err := http.ReadResponse(br, &http.Request{Method: http.MethodConnect})
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close() // a CONNECT response has no body; the tunnel follows
	if resp.StatusCode != http.StatusOK {
		return resp.StatusCode, ""
	}
	_, _ = fmt.Fprintf(conn, "GET / HTTP/1.1\r\nHost: %s\r\nConnection: close\r\n\r\n", dest)
	b, err := io.ReadAll(br)
	if err != nil && !errors.Is(err, io.EOF) {
		t.Fatal(err)
	}
	return resp.StatusCode, string(b)
}

// TestDevHost: the one dev destination is dialed although it is private,
// but never on another port, and never to loopback or link-local
// addresses.
func TestDevHost(t *testing.T) {
	t.Parallel()
	p, err := NewPolicy(nil)
	if err != nil {
		t.Fatal(err)
	}
	dial := func(addr, resolvesTo string) error {
		x := &Proxy{
			Policy: p, DevHost: "host.docker.internal:8080", DialTimeout: 50 * time.Millisecond,
			Lookup: func(context.Context, string) ([]netip.Addr, error) {
				return []netip.Addr{netip.MustParseAddr(resolvesTo)}, nil
			},
		}
		c, err := x.Dial(t.Context(), "tcp", addr)
		if c != nil {
			_ = c.Close()
		}
		return err
	}
	// 10.255.255.1 is private and unrouted: the dial is attempted, then
	// fails or times out, but it is not refused.
	if err := dial("host.docker.internal:8080", "10.255.255.1"); errors.Is(err, ErrDenied) {
		t.Errorf("dev host on a private address: %v", err)
	}
	if err := dial("HOST.docker.internal.:8080", "10.255.255.1"); errors.Is(err, ErrDenied) {
		t.Errorf("dev host spelled differently: %v", err)
	}
	for _, c := range []struct{ addr, ip string }{
		{"host.docker.internal:8081", "10.255.255.1"},
		{"host.docker.internal:443", "10.255.255.1"},
		{"other.internal:8080", "10.255.255.1"},
		{"host.docker.internal:8080", "169.254.169.254"},
		{"host.docker.internal:8080", "127.0.0.1"},
	} {
		if err := dial(c.addr, c.ip); !errors.Is(err, ErrDenied) {
			t.Errorf("Dial(%s → %s) = %v, want ErrDenied", c.addr, c.ip, err)
		}
	}
}

func TestCheckDevHost(t *testing.T) {
	t.Parallel()
	if err := CheckDevHost("host.docker.internal:8080"); err != nil {
		t.Error(err)
	}
	for _, bad := range []string{"host.docker.internal", "10.0.0.1:8080", "*.internal:8080", "host:0", "host:http", "Host:80"} {
		if CheckDevHost(bad) == nil {
			t.Errorf("CheckDevHost(%q) accepted", bad)
		}
	}
}
