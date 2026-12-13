package httpx

import (
	"net/http"
	"net/http/httptest"
	"net/netip"
	"testing"
)

func TestClientIP(t *testing.T) {
	t.Parallel()
	lb := []netip.Prefix{netip.MustParsePrefix("10.0.0.0/8"), netip.MustParsePrefix("fd00::/8")}
	tests := []struct {
		name    string
		peer    string
		xff     []string
		trusted []netip.Prefix
		want    string
	}{
		{"no proxies trusted: the header is ignored", "203.0.113.9:4000", []string{"198.51.100.1"}, nil, "203.0.113.9"},
		{"peer is not a trusted proxy", "203.0.113.9:4000", []string{"198.51.100.1"}, lb, "203.0.113.9"},
		{"one load balancer", "10.0.0.5:4000", []string{"198.51.100.1"}, lb, "198.51.100.1"},
		{"spoofed left entries are skipped", "10.0.0.5:4000", []string{"1.2.3.4, 198.51.100.1"}, lb, "198.51.100.1"},
		{"two trusted hops", "10.0.0.5:4000", []string{"198.51.100.1, 10.0.0.7"}, lb, "198.51.100.1"},
		{"several headers join in order", "10.0.0.5:4000", []string{"1.2.3.4", "198.51.100.1"}, lb, "198.51.100.1"},
		{"garbage stops the walk", "10.0.0.5:4000", []string{"198.51.100.1, nonsense, 10.0.0.7"}, lb, "10.0.0.7"},
		{"only trusted hops", "10.0.0.5:4000", []string{"10.0.0.6"}, lb, "10.0.0.6"},
		{"no header from a trusted peer", "10.0.0.5:4000", nil, lb, "10.0.0.5"},
		{"ipv6 behind a trusted proxy", "[fd00::1]:4000", []string{"2001:db8::7"}, lb, "2001:db8::7"},
		{"ipv4-mapped peer", "[::ffff:203.0.113.9]:4000", nil, nil, "203.0.113.9"},
	}
	for _, tt := range tests {
		r := httptest.NewRequest(http.MethodGet, "/", nil)
		r.RemoteAddr = tt.peer
		for _, h := range tt.xff {
			r.Header.Add("X-Forwarded-For", h)
		}
		if got := ClientIP(r, tt.trusted); got.String() != tt.want {
			t.Errorf("%s: ClientIP = %s, want %s", tt.name, got, tt.want)
		}
	}
}
