// Package auth signs users in (email magic link, GitHub OAuth) and manages
// their dashboard sessions (.docs/04-frontend/auth-and-rbac.md). Every token
// is random, sent to the user once, and stored only as a SHA-256 hash.
package auth

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"time"

	"github.com/google/uuid"

	"github.com/august-dev/august/backend/internal/config"
	"github.com/august-dev/august/backend/internal/github"
	"github.com/august-dev/august/backend/internal/httpx"
	"github.com/august-dev/august/backend/internal/jobs"
	"github.com/august-dev/august/backend/internal/mail"
	"github.com/august-dev/august/backend/internal/ratelimit"
	"github.com/august-dev/august/backend/internal/store"
)

// Cookie and header names.
const (
	// SessionCookie holds the session token. The __Host- prefix forces Secure,
	// Path=/ and no Domain, so subdomains cannot set or read it.
	SessionCookie = "__Host-august_session"
	// OAuthCookie holds the GitHub OAuth state and PKCE verifier during sign-in.
	OAuthCookie = "__Host-august_oauth"
	// CSRFHeader must carry CSRFToken(session) on every mutating request.
	CSRFHeader = "X-CSRF-Token"
)

// Lifetimes and limits.
const (
	SessionTTL         = 30 * 24 * time.Hour // sliding: renewed while the session is used
	sessionExtendAfter = time.Hour           // renew at most this often, to save writes
	LoginTokenTTL      = 15 * time.Minute
	loginRateWindow    = 15 * time.Minute
	loginRateMax       = 5 // magic links per email address per window
)

// Errors returned to the API layer.
var (
	ErrUnauthenticated = errors.New("not signed in")
	ErrInvalidEmail    = errors.New("invalid email address")
	ErrRateLimited     = errors.New("too many sign-in links requested; try again later")
)

// Mailer sends one email.
type Mailer interface {
	Send(ctx context.Context, m mail.Message) error
}

// Options configures New.
type Options struct {
	Store *store.Store
	// Jobs enqueues sign-in emails (the API process).
	Jobs jobs.Enqueuer
	// Mailer sends them (the worker process, MagicLinkWorker).
	Mailer Mailer
	Log    *slog.Logger
	// PublicURL is the dashboard origin; links and redirects point there.
	PublicURL *url.URL
	// GitHub enables GitHub sign-in when non-nil.
	GitHub *config.GitHub
	// HTTPClient calls GitHub; nil uses a client with a 10-second timeout.
	HTTPClient *http.Client
}

// Service implements sign-in and sessions.
type Service struct {
	store     *store.Store
	jobs      jobs.Enqueuer
	mailer    Mailer
	emails    *ratelimit.Limiter
	log       *slog.Logger
	publicURL *url.URL
	github    *githubLogin // nil when GitHub sign-in is off
}

// New returns a Service.
func New(o Options) *Service {
	s := &Service{
		store: o.Store, jobs: o.Jobs, mailer: o.Mailer, log: o.Log, publicURL: o.PublicURL,
		emails: ratelimit.New(o.Store, "magic-link-email", loginRateMax, loginRateWindow),
	}
	if gh := o.GitHub; gh != nil {
		s.github = &githubLogin{
			oauth: github.NewOAuth(gh.ClientID, gh.ClientSecret, gh.WebURL, o.HTTPClient,
				s.DashboardURL("/api/v1/auth/github/callback"), "read:user", "user:email"),
			api: github.NewClient(gh.APIURL, o.HTTPClient),
		}
	}
	return s
}

// Client describes who is calling, recorded on new sessions.
type Client struct {
	IP        string
	UserAgent string
}

// Identity is an authenticated caller.
type Identity struct {
	User    store.User
	Session store.Session
	// token is the raw session token, needed to derive the CSRF token.
	token string
}

// CSRFToken is the value the caller must send in CSRFHeader.
func (id Identity) CSRFToken() string { return CSRFToken(id.token) }

// Authenticate resolves a session cookie value to its user and renews the
// session's expiry if it has not been renewed for an hour.
func (s *Service) Authenticate(ctx context.Context, token string) (Identity, error) {
	if token == "" {
		return Identity{}, ErrUnauthenticated
	}
	row, err := s.store.GetSessionByTokenHash(ctx, hashToken(token))
	if errors.Is(err, store.ErrNotFound) {
		return Identity{}, ErrUnauthenticated
	}
	if err != nil {
		return Identity{}, fmt.Errorf("load session: %w", err)
	}
	if time.Since(row.Session.LastSeenAt) > sessionExtendAfter {
		err := s.store.ExtendSession(ctx, store.ExtendSessionParams{ID: row.Session.ID, TtlSeconds: SessionTTL.Seconds()})
		if err != nil {
			return Identity{}, fmt.Errorf("extend session: %w", err)
		}
	}
	return Identity{User: row.User, Session: row.Session, token: token}, nil
}

// Logout ends the caller's session.
func (s *Service) Logout(ctx context.Context, id Identity) error {
	return s.RevokeSession(ctx, id.User.ID, id.Session.ID)
}

// RevokeSession deletes one of user's sessions. Revoking a session that is
// gone, or that belongs to someone else, is a silent no-op.
func (s *Service) RevokeSession(ctx context.Context, userID, sessionID uuid.UUID) error {
	if err := s.store.DeleteUserSession(ctx, store.DeleteUserSessionParams{ID: sessionID, UserID: userID}); err != nil {
		return fmt.Errorf("delete session: %w", err)
	}
	return nil
}

// startSession creates a session for user and returns its cookie.
func (s *Service) startSession(ctx context.Context, userID uuid.UUID, c Client) (*http.Cookie, error) {
	token, hash := newToken()
	_, err := s.store.CreateSession(ctx, store.CreateSessionParams{
		UserID: userID, TokenHash: hash, Ip: c.IP, UserAgent: truncate(c.UserAgent, 256), TtlSeconds: SessionTTL.Seconds(),
	})
	if err != nil {
		return nil, fmt.Errorf("create session: %w", err)
	}
	return httpx.Cookie(SessionCookie, token, SessionTTL), nil
}

// ClearSessionCookie returns a cookie that deletes the session cookie.
func ClearSessionCookie() *http.Cookie { return httpx.Cookie(SessionCookie, "", -1) }

// newToken returns a random 256-bit token (base64url) and its hash.
func newToken() (string, []byte) {
	b := make([]byte, 32)
	_, _ = rand.Read(b) // crypto/rand.Read never returns an error
	t := base64.RawURLEncoding.EncodeToString(b)
	return t, hashToken(t)
}

// hashToken is the form in which tokens are stored and looked up.
func hashToken(token string) []byte {
	h := sha256.Sum256([]byte(token))
	return h[:]
}

// CSRFToken derives the CSRF token from a session token, so it needs no
// storage and is useless without the session it belongs to.
func CSRFToken(sessionToken string) string {
	mac := hmac.New(sha256.New, []byte(sessionToken))
	mac.Write([]byte("august-csrf-v1"))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

// ValidCSRF reports, in constant time, whether header is the CSRF token for id.
func ValidCSRF(id Identity, header string) bool {
	return hmac.Equal([]byte(id.CSRFToken()), []byte(header))
}

// truncate cuts s to at most n bytes.
func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n]
}

// identityKey is the context key for the caller's Identity.
type identityKey struct{}

// WithIdentity returns ctx carrying id.
func WithIdentity(ctx context.Context, id Identity) context.Context {
	return context.WithValue(ctx, identityKey{}, id)
}

// IdentityFrom returns the caller set by WithIdentity.
func IdentityFrom(ctx context.Context) (Identity, bool) {
	id, ok := ctx.Value(identityKey{}).(Identity)
	return id, ok
}
