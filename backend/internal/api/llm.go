package api

import (
	"errors"
	"io"
	"net/http"

	"github.com/august-dev/august/backend/internal/gateway"
	"github.com/august-dev/august/backend/internal/store"

	"github.com/august-dev/august/runner/llm"
)

// llmPath is the LLM gateway, under the runner protocol so runnerAuth
// authenticates it with the run token. The agent points Anthropic's SDK at
// <api>/v1/runner/runs/<run>/llm (its base URL) and the SDK adds
// /v1/messages. It is operation llmMessages in api/openapi.yaml, served
// here rather than by the generated server so the body passes through as is.
// A self-hosted runner's gateway serves the same route (runner/llm).
const llmPath = llm.GatewayPath

// PurposeHeader names what a model call is for (LLMPurpose).
const PurposeHeader = "X-August-Purpose"

// llmMessages forwards one Messages request through the gateway.
func (s *Server) llmMessages(w http.ResponseWriter, r *http.Request) {
	run, ok := runFrom(r.Context())
	if !ok {
		WriteProblem(w, r, http.StatusUnauthorized, "run token required")
		return
	}
	body, err := io.ReadAll(r.Body)
	if err != nil {
		WriteProblem(w, r, http.StatusRequestEntityTooLarge, "request body too large")
		return
	}
	reply, err := s.LLM.Call(r.Context(), run, store.LlmPurpose(r.Header.Get(PurposeHeader)), body)
	if up, ok := errors.AsType[*llm.Upstream](err); ok {
		if up.Status == http.StatusUnauthorized || up.Status == http.StatusForbidden {
			// The gateway's key, not the run's token: the agent cannot fix it.
			s.Log.ErrorContext(r.Context(), "LLM provider refused the gateway's key", "status", up.Status)
			WriteProblem(w, r, http.StatusBadGateway, "the LLM provider refused the gateway")
			return
		}
		writeJSON(w, up.Status, up.Body)
		return
	}
	switch {
	case errors.Is(err, gateway.ErrDisabled):
		WriteProblem(w, r, http.StatusServiceUnavailable, err.Error())
	case errors.Is(err, llm.ErrInvalid):
		WriteProblem(w, r, http.StatusBadRequest, err.Error())
	case errors.Is(err, gateway.ErrBudget), errors.Is(err, gateway.ErrSelfHosted):
		WriteProblem(w, r, http.StatusForbidden, err.Error())
	case err != nil:
		s.Log.ErrorContext(r.Context(), "LLM gateway", "error", err, "run", run.ID)
		InternalError(w, r)
	default:
		writeJSON(w, http.StatusOK, reply)
	}
}

// writeJSON writes a JSON body as is, never to be sniffed as a page.
func writeJSON(w http.ResponseWriter, status int, body []byte) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(status)
	// The client went away if this fails. gosec G705 (XSS) does not apply:
	// the body is the provider's JSON, served as JSON to the run's agent.
	_, _ = w.Write(body) //nolint:gosec // see above
}
