package api

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/getkin/kin-openapi/openapi3"

	"github.com/august-dev/august/backend/internal/auth"
	"github.com/august-dev/august/backend/internal/httpx"
	"github.com/august-dev/august/backend/internal/ratelimit"
	"github.com/august-dev/august/backend/internal/rbac"
	"github.com/august-dev/august/backend/internal/selfhosted"
	"github.com/august-dev/august/backend/internal/store"
)

// capabilityExt names the capability an org-scoped operation needs.
const capabilityExt = "x-august-capability"

// Per-IP limit on every /v1/auth/ operation: a person signs in with two or
// three requests; this stops email bombing and token guessing from one host.
const (
	authPathPrefix = "/v1/auth/"
	authIPMax      = 30
	authIPWindow   = 10 * time.Minute
)

// Per-IP limit on operations authenticated by an org API token. Generous:
// GitHub-hosted runners of many customers share addresses.
const (
	orgTokenIPMax    = 300
	orgTokenIPWindow = 10 * time.Minute
)

// guard enforces, per operation:
//   - a per-IP rate limit on /v1/auth/ operations;
//   - same-origin browser requests for every unsafe method;
//   - a valid session plus CSRF token unless the spec says `security: []`,
//     the run token (runnerAuth checked it; the guard needs its run) or the
//     org API token (checked here, after a per-IP rate limit);
//   - for operations under /v1/orgs/{org}, membership of that org with the
//     operation's x-august-capability (rbac). Non-members get 404.
type guard struct {
	auth       *auth.Service
	store      *store.Store
	public     map[string]bool            // lower-cased operationId → needs no session
	runner     map[string]bool            // lower-cased operationId → authenticated by run token
	orgToken   map[string]bool            // lower-cased operationId → authenticated by org API token
	limited    map[string]bool            // lower-cased operationId → under authPathPrefix
	capability map[string]rbac.Capability // lower-cased operationId → org capability
	authIPs    *ratelimit.Limiter
	tokenIPs   *ratelimit.Limiter
	selfHosted *selfhosted.Service
	origin     string // the dashboard origin, e.g. "https://app.example.com"
}

// newGuard reads each operation's security and capability from the embedded
// spec, so api/openapi.yaml is the one place that declares them. It refuses
// a spec where an {org} operation lacks a capability, or names an unknown one.
func newGuard(a *auth.Service, sh *selfhosted.Service, st *store.Store, publicURL *url.URL) (*guard, error) {
	spec, err := GetSwagger()
	if err != nil {
		return nil, fmt.Errorf("load embedded openapi spec: %w", err)
	}
	g := &guard{
		auth: a, store: st, public: map[string]bool{}, runner: map[string]bool{}, orgToken: map[string]bool{}, limited: map[string]bool{},
		capability: map[string]rbac.Capability{}, selfHosted: sh,
		authIPs:  ratelimit.New(st, "auth-ip", authIPMax, authIPWindow),
		tokenIPs: ratelimit.New(st, "org-token-ip", orgTokenIPMax, orgTokenIPWindow),
		origin:   publicURL.Scheme + "://" + publicURL.Host,
	}
	for path, item := range spec.Paths.Map() {
		for _, op := range item.Operations() {
			id := strings.ToLower(op.OperationID)
			if op.Security != nil && len(*op.Security) == 0 {
				g.public[id] = true
			}
			if g.runner[id], err = runTokenOp(path, op.Security); err != nil {
				return nil, fmt.Errorf("openapi %s: %w", op.OperationID, err)
			}
			g.orgToken[id] = onlyScheme(op.Security, "orgToken")
			g.limited[id] = strings.HasPrefix(path, authPathPrefix)
			c, err := opCapability(path, op.Extensions[capabilityExt])
			if err != nil {
				return nil, fmt.Errorf("openapi %s: %w", op.OperationID, err)
			}
			if c != "" {
				g.capability[id] = c
			}
		}
	}
	return g, nil
}

// runTokenOp reports whether an operation is authenticated by run token,
// which only operations under runnerPrefix may be, and they all must be:
// runnerAuth guards exactly that prefix.
func runTokenOp(path string, sec *openapi3.SecurityRequirements) (bool, error) {
	uses := onlyScheme(sec, "runToken")
	under := strings.HasPrefix(path, runnerPrefix)
	if uses != under {
		return false, fmt.Errorf("%s: operations under %s, and only they, use the runToken scheme alone", path, runnerPrefix)
	}
	return uses, nil
}

// onlyScheme reports whether sec requires exactly the one scheme.
func onlyScheme(sec *openapi3.SecurityRequirements, scheme string) bool {
	return sec != nil && len(*sec) == 1 && len((*sec)[0]) == 1 && (*sec)[0][scheme] != nil
}

// opCapability validates an operation's x-august-capability against its path.
func opCapability(path string, ext any) (rbac.Capability, error) {
	scoped := strings.Contains(path, "{org}")
	name, _ := ext.(string)
	switch {
	case scoped && name == "":
		return "", fmt.Errorf("%s needs %s", path, capabilityExt)
	case !scoped && ext != nil:
		return "", fmt.Errorf("%s is not under {org} but sets %s", path, capabilityExt)
	case scoped && !slices.Contains(rbac.All(), rbac.Capability(name)):
		return "", fmt.Errorf("unknown capability %q", name)
	}
	return rbac.Capability(name), nil
}

// middleware is a StrictMiddlewareFunc. operationID arrives in its Go
// spelling ("GetMe" for getMe), hence the lower-cased lookup.
func (g *guard) middleware(f StrictHandlerFunc, operationID string) StrictHandlerFunc {
	public := g.public[strings.ToLower(operationID)]
	runner := g.runner[strings.ToLower(operationID)]
	orgToken := g.orgToken[strings.ToLower(operationID)]
	limited := g.limited[strings.ToLower(operationID)]
	capability := g.capability[strings.ToLower(operationID)]
	return func(ctx context.Context, w http.ResponseWriter, r *http.Request, req any) (any, error) {
		if limited {
			if err := g.limitAuth(ctx, r); err != nil {
				return nil, err
			}
		}
		unsafe := r.Method != http.MethodGet && r.Method != http.MethodHead && r.Method != http.MethodOptions
		if unsafe && !g.sameOrigin(r) {
			return nil, problem(http.StatusForbidden, "cross-origin request refused")
		}
		ctx = withClient(ctx, clientOf(r))
		if public {
			return f(ctx, w, r, req)
		}
		if runner {
			if _, ok := runFrom(ctx); !ok {
				return nil, problem(http.StatusUnauthorized, "run token required")
			}
			return f(ctx, w, r, req)
		}
		if orgToken {
			t, err := g.apiToken(ctx, r)
			if err != nil {
				return nil, err
			}
			return f(withAPIToken(ctx, t), w, r, req)
		}

		id, err := g.session(ctx, r, unsafe)
		if err != nil {
			return nil, err
		}
		ctx = auth.WithIdentity(ctx, id)
		if capability != "" {
			if ctx, err = g.authorize(ctx, id, r.PathValue("org"), capability); err != nil {
				return nil, err
			}
		}
		return f(ctx, w, r, req)
	}
}

// session authenticates the session cookie, and for an unsafe method its
// CSRF token.
func (g *guard) session(ctx context.Context, r *http.Request, unsafe bool) (auth.Identity, error) {
	c, err := r.Cookie(auth.SessionCookie)
	if err != nil {
		return auth.Identity{}, problem(http.StatusUnauthorized, "sign in required")
	}
	id, err := g.auth.Authenticate(ctx, c.Value)
	if errors.Is(err, auth.ErrUnauthenticated) {
		return auth.Identity{}, problem(http.StatusUnauthorized, "sign in required")
	}
	if err != nil {
		return auth.Identity{}, err
	}
	if unsafe && !auth.ValidCSRF(id, r.Header.Get(auth.CSRFHeader)) {
		return auth.Identity{}, problem(http.StatusForbidden, "missing or invalid "+auth.CSRFHeader)
	}
	return id, nil
}

// limitAuth counts a /v1/auth/ request against the client's address.
func (g *guard) limitAuth(ctx context.Context, r *http.Request) error {
	err := g.authIPs.Allow(ctx, ratelimit.IPKey(httpx.ClientIPOf(r)))
	if errors.Is(err, ratelimit.ErrLimited) {
		return tooManyRequests(err, "too many sign-in requests from your network; try again later")
	}
	return err
}

// apiToken authenticates the bearer org API token, after counting the
// request against the client's address.
func (g *guard) apiToken(ctx context.Context, r *http.Request) (store.ApiToken, error) {
	err := g.tokenIPs.Allow(ctx, ratelimit.IPKey(httpx.ClientIPOf(r)))
	if errors.Is(err, ratelimit.ErrLimited) {
		return store.ApiToken{}, tooManyRequests(err, "too many requests from your network; try again later")
	}
	if err != nil {
		return store.ApiToken{}, err
	}
	secret, _ := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	t, err := g.selfHosted.Authenticate(ctx, secret)
	if errors.Is(err, selfhosted.ErrUnauthenticated) {
		return store.ApiToken{}, problem(http.StatusUnauthorized, err.Error())
	}
	return t, err
}

// authorize loads the caller's membership of the org slug and checks c.
func (g *guard) authorize(ctx context.Context, id auth.Identity, slug string, c rbac.Capability) (context.Context, error) {
	row, err := g.store.GetAccessBySlug(ctx, store.GetAccessBySlugParams{UserID: id.User.ID, Slug: slug})
	if errors.Is(err, store.ErrNotFound) {
		return nil, problem(http.StatusNotFound, "no such org") // the same for non-members, so orgs are not revealed
	}
	if err != nil {
		return nil, fmt.Errorf("load membership: %w", err)
	}
	if !rbac.Can(row.Role, c) {
		return nil, problem(http.StatusForbidden, fmt.Sprintf("your role (%s) lacks %s", row.Role, c))
	}
	return rbac.WithAccess(ctx, rbac.Access{Org: row.Org, Role: row.Role}), nil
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

// clientOf describes the caller for session records, with the client IP
// httpx resolved behind trusted proxies.
func clientOf(r *http.Request) auth.Client {
	return auth.Client{IP: httpx.ClientIPOf(r).String(), UserAgent: r.UserAgent()}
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

// access returns the caller's membership of the request's org. The guard
// sets it on every {org} operation, so a missing one is a server bug.
func access(ctx context.Context) (rbac.Access, error) {
	a, ok := rbac.AccessFrom(ctx)
	if !ok {
		return rbac.Access{}, errors.New("api: no org access on an org-scoped operation")
	}
	return a, nil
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
