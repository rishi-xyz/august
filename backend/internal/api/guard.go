package api

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"

	"github.com/august-dev/august/backend/internal/auth"
)

// guard enforces, per operation: same-origin browser requests for every
// unsafe method, and a valid session plus CSRF token for every operation the
// spec does not mark `security: []`.
type guard struct {
	auth   *auth.Service
	public map[string]bool // lower-cased operationId → needs no session
	origin string          // the dashboard origin, e.g. "https://app.example.com"
}

// newGuard reads the public operations from the embedded spec, so
// api/openapi.yaml is the one place that decides what needs a session.
func newGuard(a *auth.Service, publicURL *url.URL) (*guard, error) {
	spec, err := GetSwagger()
	if err != nil {
		return nil, fmt.Errorf("load embedded openapi spec: %w", err)
	}
	g := &guard{auth: a, public: map[string]bool{}, origin: publicURL.Scheme + "://" + publicURL.Host}
	for _, item := range spec.Paths.Map() {
		for _, op := range item.Operations() {
			if op.Security != nil && len(*op.Security) == 0 {
				g.public[strings.ToLower(op.OperationID)] = true
			}
		}
	}
	return g, nil
}

// middleware is a StrictMiddlewareFunc. operationID arrives in its Go
// spelling ("GetMe" for getMe), hence the lower-cased lookup.
func (g *guard) middleware(f StrictHandlerFunc, operationID string) StrictHandlerFunc {
	public := g.public[strings.ToLower(operationID)]
	return func(ctx context.Context, w http.ResponseWriter, r *http.Request, req any) (any, error) {
		unsafe := r.Method != http.MethodGet && r.Method != http.MethodHead && r.Method != http.MethodOptions
		if unsafe && !g.sameOrigin(r) {
			return nil, problem(http.StatusForbidden, "cross-origin request refused")
		}
		ctx = withClient(ctx, clientOf(r))
		if public {
			return f(ctx, w, r, req)
		}

		c, err := r.Cookie(auth.SessionCookie)
		if err != nil {
			return nil, problem(http.StatusUnauthorized, "sign in required")
		}
		id, err := g.auth.Authenticate(ctx, c.Value)
		if errors.Is(err, auth.ErrUnauthenticated) {
			return nil, problem(http.StatusUnauthorized, "sign in required")
		}
		if err != nil {
			return nil, err
		}
		if unsafe && !auth.ValidCSRF(id, r.Header.Get(auth.CSRFHeader)) {
			return nil, problem(http.StatusForbidden, "missing or invalid "+auth.CSRFHeader)
		}
		return f(auth.WithIdentity(ctx, id), w, r, req)
	}
}

// sameOrigin rejects browser requests made from another site. Requests
// without browser headers (CLIs, runners) pass; they cannot carry a victim's
// cookies, and they authenticate by other means.
func (g *guard) sameOrigin(r *http.Request) bool {
	if r.Header.Get("Sec-Fetch-Site") == "cross-site" {
		return false
	}
	o := r.Header.Get("Origin")
	return o == "" || o == g.origin
}

// clientOf describes the caller for session records. RemoteAddr is the direct
// peer; trusting X-Forwarded-For waits for the deployment's proxy setup.
func clientOf(r *http.Request) auth.Client {
	ip, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		ip = r.RemoteAddr
	}
	return auth.Client{IP: ip, UserAgent: r.UserAgent()}
}

// clientKey is the context key for the caller's auth.Client.
type clientKey struct{}

func withClient(ctx context.Context, c auth.Client) context.Context {
	return context.WithValue(ctx, clientKey{}, c)
}

// clientFrom returns the caller set by the guard.
func clientFrom(ctx context.Context) auth.Client {
	c, _ := ctx.Value(clientKey{}).(auth.Client)
	return c
}

// identity returns the signed-in caller. The guard sets it on every
// non-public operation, so a missing one is a server bug.
func identity(ctx context.Context) (auth.Identity, error) {
	id, ok := auth.IdentityFrom(ctx)
	if !ok {
		return auth.Identity{}, errors.New("api: no identity on a session-only operation")
	}
	return id, nil
}
