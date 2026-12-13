// Package api implements the control-plane HTTP API defined in api/openapi.yaml.
// Routing, request decoding and response encoding are generated (api.gen.go,
// `make gen`); this package holds the handler logic and the per-operation
// guard (session, CSRF, origin).
package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"

	"github.com/august-dev/august/backend/internal/auth"
	"github.com/august-dev/august/backend/internal/org"
	"github.com/august-dev/august/backend/internal/store"
	"github.com/august-dev/august/backend/internal/telemetry"
)

// maxBodyBytes caps a request body. Large uploads go straight to object
// storage through presigned URLs, never through the API.
const maxBodyBytes = 1 << 20

// Server implements every operation of the generated StrictServerInterface.
type Server struct {
	Auth  *auth.Service
	Orgs  *org.Service
	Store *store.Store
	Log   *slog.Logger
}

var _ StrictServerInterface = (*Server)(nil)

// NewHandler returns the http.Handler that serves the whole API through the
// generated router. publicURL is the dashboard origin that browser requests
// must come from. Errors become RFC 9457 problems; unexpected ones go to s.Log.
func NewHandler(s *Server, publicURL *url.URL) (http.Handler, error) {
	g, err := newGuard(s.Auth, s.Store, publicURL)
	if err != nil {
		return nil, err
	}
	badRequest := func(w http.ResponseWriter, r *http.Request, err error) {
		WriteProblem(w, r, http.StatusBadRequest, err.Error())
	}
	strict := NewStrictHandlerWithOptions(s, []StrictMiddlewareFunc{g.middleware}, StrictHTTPServerOptions{
		RequestErrorHandlerFunc: badRequest,
		ResponseErrorHandlerFunc: func(w http.ResponseWriter, r *http.Request, err error) {
			if p, ok := errors.AsType[*problemError](err); ok {
				WriteProblem(w, r, p.status, p.detail)
				return
			}
			s.Log.ErrorContext(r.Context(), "handler error", slog.Any("error", err))
			WriteProblem(w, r, http.StatusInternalServerError, "")
		},
	})
	h := HandlerWithOptions(strict, StdHTTPServerOptions{ErrorHandlerFunc: badRequest})
	return http.MaxBytesHandler(h, maxBodyBytes), nil
}

// problemError makes a handler or the guard answer with a problem response.
type problemError struct {
	status int
	detail string
}

// Error describes the problem.
func (e *problemError) Error() string { return fmt.Sprintf("%d %s", e.status, e.detail) }

// problem returns an error answered as an RFC 9457 problem with status.
// detail is shown to the caller, so it must not leak internals.
func problem(status int, detail string) error { return &problemError{status: status, detail: detail} }

// InternalError writes a 500 problem without detail, so internals never leak.
// It is the response used after a recovered panic.
func InternalError(w http.ResponseWriter, r *http.Request) {
	WriteProblem(w, r, http.StatusInternalServerError, "")
}

// WriteProblem writes an RFC 9457 problem response for status, tagged with the
// request ID. detail must be safe to show to the caller; pass "" to omit it.
func WriteProblem(w http.ResponseWriter, r *http.Request, status int, detail string) {
	p := Problem{Type: "about:blank", Title: http.StatusText(status), Status: status}
	if detail != "" {
		p.Detail = &detail
	}
	if id := telemetry.RequestID(r.Context()); id != "" {
		p.RequestId = &id
	}
	w.Header().Set("Content-Type", "application/problem+json")
	w.WriteHeader(status)
	// The status line is already sent; an encode error can only mean the client went away.
	_ = json.NewEncoder(w).Encode(p)
}

// GetHealthz answers liveness probes.
func (*Server) GetHealthz(context.Context, GetHealthzRequestObject) (GetHealthzResponseObject, error) {
	return GetHealthz200JSONResponse{Status: Ok}, nil
}
