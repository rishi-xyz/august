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
	"math"
	"net/http"
	"net/url"
	"strconv"
	"sync/atomic"
	"time"

	"github.com/august-dev/august/backend/internal/artifact"
	"github.com/august-dev/august/backend/internal/auth"
	"github.com/august-dev/august/backend/internal/blob"
	"github.com/august-dev/august/backend/internal/config"
	"github.com/august-dev/august/backend/internal/flow"
	"github.com/august-dev/august/backend/internal/gateway"
	"github.com/august-dev/august/backend/internal/github"
	"github.com/august-dev/august/backend/internal/githubapp"
	"github.com/august-dev/august/backend/internal/invite"
	"github.com/august-dev/august/backend/internal/jobs"
	"github.com/august-dev/august/backend/internal/models"
	"github.com/august-dev/august/backend/internal/org"
	"github.com/august-dev/august/backend/internal/ratelimit"
	"github.com/august-dev/august/backend/internal/results"
	"github.com/august-dev/august/backend/internal/secrets"
	"github.com/august-dev/august/backend/internal/selfhosted"
	"github.com/august-dev/august/backend/internal/setup"
	"github.com/august-dev/august/backend/internal/store"
	"github.com/august-dev/august/backend/internal/telemetry"

	"github.com/august-dev/august/runner/llm"
)

// maxBodyBytes caps a request body. Large uploads go straight to object
// storage through presigned URLs, never through the API.
const maxBodyBytes = 1 << 20

// Options configures New.
type Options struct {
	Store *store.Store
	Log   *slog.Logger
	// PublicURL is the dashboard origin (config.Config.PublicURL).
	PublicURL *url.URL
	// GitHub enables GitHub sign-in, and with an App, connecting repositories.
	GitHub *config.GitHub
	// S3 is artifact storage.
	S3 config.S3
	// SecretsKey wraps the orgs' data keys (config.Config.SecretsKey).
	SecretsKey []byte
	// LLM is the gateway's provider key and budget.
	LLM config.LLM
	// RunTimeout bounds a self-hosted run's token (config.Config.RunTimeout).
	RunTimeout time.Duration
	// HTTPClient calls GitHub; nil uses one with a 10-second timeout.
	HTTPClient *http.Client
}

// New builds the services and returns the handler for the whole API. It is
// the one place they are wired together, for cmd/api and for tests.
func New(o Options) (http.Handler, error) {
	q, err := jobs.NewInserter(o.Store, o.Log)
	if err != nil {
		return nil, err
	}
	sec, err := secrets.New(o.Store, o.SecretsKey)
	if err != nil {
		return nil, err
	}
	a := auth.New(auth.Options{
		Store: o.Store, Jobs: q, Log: o.Log, PublicURL: o.PublicURL, GitHub: o.GitHub, HTTPClient: o.HTTPClient,
	})
	gh := githubapp.New(githubapp.Options{
		Store: o.Store, Log: o.Log, Jobs: q, GitHub: o.GitHub, HTTPClient: o.HTTPClient,
		CallbackURL: a.DashboardURL("/api/v1/github/install/callback"), DashboardURL: o.PublicURL,
	})
	mod := models.New(models.Options{Store: o.Store, Secrets: sec, AllowPrivate: o.LLM.AllowPrivate})
	llmGateway := gateway.New(o.Store, o.LLM, mod)
	inv := invite.New(invite.Options{Store: o.Store, Jobs: q, PublicURL: o.PublicURL, Log: o.Log})
	return newHandler(&Server{
		Auth: a, Orgs: org.New(o.Store), Invites: inv, GitHub: gh, Artifacts: artifact.New(o.Store, blob.New(o.S3)),
		Results: results.New(o.Store, q), LLM: llmGateway, Flows: flow.New(o.Store),
		SelfHosted: selfhosted.New(o.Store, q, o.RunTimeout), Jobs: q, Store: o.Store, Log: o.Log,
		Secrets: sec, Models: mod,
		Setup: setup.New(setup.Options{Store: o.Store, Jobs: q, GitHub: gh, Gateway: llmGateway, Log: o.Log}),
	}, o.PublicURL)
}

// Server implements every operation of the generated StrictServerInterface.
type Server struct {
	Auth      *auth.Service
	Orgs      *org.Service
	Invites   *invite.Service
	GitHub    *githubapp.Service
	Artifacts *artifact.Service
	Results   *results.Service
	LLM       *gateway.Service
	Flows     *flow.Service
	// SelfHosted holds org API tokens and registers self-hosted runs.
	SelfHosted *selfhosted.Service
	// Secrets stores repositories' secrets.
	Secrets *secrets.Service
	// Models stores orgs' own model providers.
	Models *models.Service
	// Setup proposes a repository's august.yml.
	Setup *setup.Service
	Jobs  jobs.Enqueuer
	Store *store.Store
	Log   *slog.Logger
	// streams counts the open run event streams (runEvents).
	streams atomic.Int32
}

var _ StrictServerInterface = (*Server)(nil)

// newHandler returns the http.Handler that serves the whole API through the
// generated router. publicURL is the dashboard origin that browser requests
// must come from. Errors become RFC 9457 problems; unexpected ones go to s.Log.
func newHandler(s *Server, publicURL *url.URL) (http.Handler, error) {
	g, err := newGuard(s.Auth, s.SelfHosted, s.Store, publicURL)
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
				if p.retryAfter > 0 {
					w.Header().Set("Retry-After", strconv.Itoa(int(math.Ceil(p.retryAfter.Seconds()))))
				}
				WriteProblem(w, r, p.status, p.detail)
				return
			}
			s.Log.ErrorContext(r.Context(), "handler error", slog.Any("error", err))
			WriteProblem(w, r, http.StatusInternalServerError, "")
		},
	})
	api := http.MaxBytesHandler(HandlerWithOptions(strict, StdHTTPServerOptions{ErrorHandlerFunc: badRequest}), maxBodyBytes)
	mux := http.NewServeMux()
	mux.Handle("POST /v1/github/webhook", http.MaxBytesHandler(http.HandlerFunc(s.githubWebhook), github.MaxWebhookBody))
	mux.Handle(runnerPrefix+"{run_id}/", http.MaxBytesHandler(s.runnerAuth(api), maxBodyBytes))
	mux.Handle("POST "+llmPath, http.MaxBytesHandler(s.runnerAuth(http.HandlerFunc(s.llmMessages)), llm.MaxBody))
	mux.Handle("/", api)
	return mux, nil
}

// problemError makes a handler or the guard answer with a problem response.
type problemError struct {
	status     int
	detail     string
	retryAfter time.Duration // sent as Retry-After when set
}

// Error describes the problem.
func (e *problemError) Error() string { return fmt.Sprintf("%d %s", e.status, e.detail) }

// problem returns an error answered as an RFC 9457 problem with status.
// detail is shown to the caller, so it must not leak internals.
func problem(status int, detail string) error { return &problemError{status: status, detail: detail} }

// tooManyRequests answers 429 with Retry-After from a rate-limit error.
func tooManyRequests(err error, detail string) error {
	return &problemError{status: http.StatusTooManyRequests, detail: detail, retryAfter: ratelimit.RetryAfter(err)}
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

// GetFeatures reports which optional features are configured, so the
// dashboard can hide what would only fail (GitHub sign-in, connecting repos).
func (s *Server) GetFeatures(context.Context, GetFeaturesRequestObject) (GetFeaturesResponseObject, error) {
	return GetFeatures200JSONResponse{GithubSignIn: s.Auth.GitHubEnabled(), GithubApp: s.GitHub.Enabled()}, nil
}

// GetHealthz answers liveness probes.
func (*Server) GetHealthz(context.Context, GetHealthzRequestObject) (GetHealthzResponseObject, error) {
	return GetHealthz200JSONResponse{Status: HealthStatusOk}, nil
}
