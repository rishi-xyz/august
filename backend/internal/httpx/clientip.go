package httpx

import (
	"context"
	"net"
	"net/http"
	"net/netip"
	"slices"
	"strings"
)

// ClientIP returns the address of the client that made r. X-Forwarded-For is
// believed only as far as it was written by proxies in trusted: it is read
// right to left, from the direct peer, up to the first address that is not a
// trusted proxy. Anyone can send the header, so with no trusted proxies (or
// a peer that is not one) the answer is the direct peer.
func ClientIP(r *http.Request, trusted []netip.Prefix) netip.Addr {
	peer := remoteAddr(r)
	if !isTrusted(peer, trusted) {
		return peer
	}
	hops := strings.Split(strings.Join(r.Header.Values("X-Forwarded-For"), ","), ",")
	client := peer
	for _, h := range slices.Backward(hops) {
		a, err := netip.ParseAddr(strings.TrimSpace(h))
		if err != nil {
			return client // garbage: nothing further left can be trusted
		}
		client = a.Unmap()
		if !isTrusted(client, trusted) {
			return client
		}
	}
	return client
}

func isTrusted(a netip.Addr, trusted []netip.Prefix) bool {
	return slices.ContainsFunc(trusted, func(p netip.Prefix) bool { return p.Contains(a) })
}

// remoteAddr parses r.RemoteAddr ("ip:port"); an unparsable one is the zero Addr.
func remoteAddr(r *http.Request) netip.Addr {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	a, _ := netip.ParseAddr(host)
	return a.Unmap()
}

// clientIPKey is the context key for the client address.
type clientIPKey struct{}

// clientIP stores the client address (ClientIP) in the request context.
func clientIP(next http.Handler, trusted []netip.Prefix) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), clientIPKey{}, ClientIP(r, trusted))))
	})
}

// ClientIPOf returns the client address Wrap resolved for r, or, outside
// Wrap (tests), the direct peer.
func ClientIPOf(r *http.Request) netip.Addr {
	if a, ok := r.Context().Value(clientIPKey{}).(netip.Addr); ok {
		return a
	}
	return remoteAddr(r)
}
