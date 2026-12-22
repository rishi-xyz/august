package api

import (
	"context"
	"errors"
	"log/slog"
	"net/http"

	"github.com/august-dev/august/backend/internal/auth"
)

// RequestMagicLink queues a sign-in email. It answers 202 for any valid address.
func (s *Server) RequestMagicLink(ctx context.Context, req RequestMagicLinkRequestObject) (RequestMagicLinkResponseObject, error) {
	err := s.Auth.RequestMagicLink(ctx, string(req.Body.Email))
	switch {
	case errors.Is(err, auth.ErrInvalidEmail):
		return nil, problem(http.StatusBadRequest, err.Error())
	case errors.Is(err, auth.ErrRateLimited):
		return nil, tooManyRequests(err, auth.ErrRateLimited.Error())
	case err != nil:
		return nil, err
	}
	return RequestMagicLink202Response{}, nil
}

// VerifyMagicLink exchanges a magic-link token for a session cookie.
func (s *Server) VerifyMagicLink(ctx context.Context, req VerifyMagicLinkRequestObject) (VerifyMagicLinkResponseObject, error) {
	c, err := s.Auth.VerifyMagicLink(ctx, req.Body.Token, clientFrom(ctx))
	if errors.Is(err, auth.ErrUnauthenticated) {
		return nil, problem(http.StatusUnauthorized, "this sign-in link is invalid, used or expired")
	}
	if err != nil {
		return nil, err
	}
	return cookieNoContent{c}, nil
}

// StartGithubLogin redirects to GitHub's consent page.
func (s *Server) StartGithubLogin(_ context.Context, req StartGithubLoginRequestObject) (StartGithubLoginResponseObject, error) {
	returnTo := ""
	if req.Params.ReturnTo != nil {
		returnTo = *req.Params.ReturnTo
	}
	location, c, err := s.Auth.StartGitHub(returnTo)
	if errors.Is(err, auth.ErrGitHubDisabled) {
		return nil, problem(http.StatusNotFound, err.Error())
	}
	if err != nil {
		return nil, err
	}
	return redirect{location: location, cookies: []*http.Cookie{c}}, nil
}

// GithubLoginCallback finishes GitHub sign-in. It always redirects to the
// dashboard: to the requested page on success, to /login?error=github on any
// failure (the reason is logged, never shown).
func (s *Server) GithubLoginCallback(ctx context.Context, req GithubLoginCallbackRequestObject) (GithubLoginCallbackResponseObject, error) {
	p := req.Params
	clear := auth.ClearOAuthCookie()
	session, returnTo, err := s.Auth.FinishGitHub(ctx, deref(p.Code), deref(p.State), deref(p.UnderscoreUnderscoreHostAugustOauth), clientFrom(ctx))
	if errors.Is(err, auth.ErrGitHubLogin) || errors.Is(err, auth.ErrGitHubDisabled) {
		s.Log.WarnContext(ctx, "github sign-in failed", slog.Any("error", err))
		return redirect{location: s.Auth.LoginErrorURL(), cookies: []*http.Cookie{clear}}, nil
	}
	if err != nil {
		return nil, err
	}
	return redirect{location: s.Auth.DashboardURL(returnTo), cookies: []*http.Cookie{clear, session}}, nil
}

// Logout ends the current session and clears its cookie.
func (s *Server) Logout(ctx context.Context, _ LogoutRequestObject) (LogoutResponseObject, error) {
	id, err := identity(ctx)
	if err != nil {
		return nil, err
	}
	if err := s.Auth.Logout(ctx, id); err != nil {
		return nil, err
	}
	return cookieNoContent{auth.ClearSessionCookie()}, nil
}

// cookieNoContent answers 204 No Content and sets cookies.
type cookieNoContent []*http.Cookie

func (c cookieNoContent) write(w http.ResponseWriter) error {
	noStore(w)
	for _, ck := range c {
		http.SetCookie(w, ck)
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// VisitVerifyMagicLinkResponse writes the response.
func (c cookieNoContent) VisitVerifyMagicLinkResponse(w http.ResponseWriter) error { return c.write(w) }

// VisitLogoutResponse writes the response.
func (c cookieNoContent) VisitLogoutResponse(w http.ResponseWriter) error { return c.write(w) }

// redirect answers 302 Found, setting cookies.
type redirect struct {
	location string
	cookies  []*http.Cookie
}

func (r redirect) write(w http.ResponseWriter) error {
	noStore(w)
	for _, ck := range r.cookies {
		http.SetCookie(w, ck)
	}
	w.Header().Set("Location", r.location)
	w.WriteHeader(http.StatusFound)
	return nil
}

// VisitStartGithubLoginResponse writes the response.
func (r redirect) VisitStartGithubLoginResponse(w http.ResponseWriter) error { return r.write(w) }

// VisitGithubLoginCallbackResponse writes the response.
func (r redirect) VisitGithubLoginCallbackResponse(w http.ResponseWriter) error { return r.write(w) }

// cacheNoStore keeps a response, often one holding a secret, out of every cache.
const cacheNoStore = "no-store"

// noStore keeps auth responses out of every cache.
func noStore(w http.ResponseWriter) { w.Header().Set("Cache-Control", cacheNoStore) }

// noStoreHeader is cacheNoStore for a generated response's Cache-Control.
func noStoreHeader() *string {
	v := cacheNoStore
	return &v
}

// optional returns nil for "", so an empty value is left out of a response.
func optional(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// deref returns *p, or "" when p is nil.
func deref(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}
