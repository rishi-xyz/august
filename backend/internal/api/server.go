// Package api implements the control-plane HTTP API defined in api/openapi.yaml.
// Routing, request decoding and response encoding are generated (api.gen.go,
// `make gen`); this package holds only the handler logic.
package api

import (
	"context"
	"net/http"
)

// Server implements every operation of the generated StrictServerInterface.
type Server struct{}

var _ StrictServerInterface = (*Server)(nil)

// NewHandler returns the http.Handler that serves the whole API through the generated router.
func NewHandler(s *Server) http.Handler {
	return Handler(NewStrictHandler(s, nil))
}

// GetHealthz answers liveness probes.
func (*Server) GetHealthz(context.Context, GetHealthzRequestObject) (GetHealthzResponseObject, error) {
	return GetHealthz200JSONResponse{Status: Ok}, nil
}
