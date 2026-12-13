// Package api implements the control-plane HTTP API defined in api/openapi.yaml.
// Routing, request decoding and response encoding are generated (api.gen.go,
// `make gen`); this package holds only the handler logic.
package api

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"

	"github.com/august-dev/august/backend/internal/telemetry"
)

// Server implements every operation of the generated StrictServerInterface.
type Server struct{}

var _ StrictServerInterface = (*Server)(nil)

// NewHandler returns the http.Handler that serves the whole API through the
// generated router. Decoding and handler errors become RFC 9457 problems.
func NewHandler(s *Server, log *slog.Logger) http.Handler {
	badRequest := func(w http.ResponseWriter, r *http.Request, err error) {
		WriteProblem(w, r, http.StatusBadRequest, err.Error())
	}
	strict := NewStrictHandlerWithOptions(s, nil, StrictHTTPServerOptions{
		RequestErrorHandlerFunc: badRequest,
		ResponseErrorHandlerFunc: func(w http.ResponseWriter, r *http.Request, err error) {
			log.ErrorContext(r.Context(), "handler error", slog.Any("error", err))
			WriteProblem(w, r, http.StatusInternalServerError, "")
		},
	})
	return HandlerWithOptions(strict, StdHTTPServerOptions{ErrorHandlerFunc: badRequest})
}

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
