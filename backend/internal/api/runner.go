package api

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/google/uuid"

	"github.com/august-dev/august/backend/internal/store"
	"github.com/august-dev/august/backend/internal/token"
)

// runnerPrefix is where the runner protocol lives; every operation under it
// is authenticated by runnerAuth with the run's token.
const runnerPrefix = "/v1/runner/runs/"

// replayedHeader marks a response served again for a repeated Idempotency-Key.
const replayedHeader = "Idempotent-Replayed"

// runnerAuth authenticates the runner protocol at the HTTP level, before
// the generated router, because idempotency needs the raw body and the
// written response:
//   - the bearer must be an unexpired run token, for the run in the path;
//   - a request repeating an Idempotency-Key gets the first response again,
//     even after the run finished (a different body with that key: 422);
//   - otherwise the run must still be booting or testing.
//
// The guard then lets the operation through only with the run this sets.
func (s *Server) runnerAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		run, ok := s.runOfToken(w, r)
		if !ok {
			return
		}
		key := r.Header.Get("Idempotency-Key")
		var hash []byte
		if key != "" && r.Method == http.MethodPost {
			body, err := io.ReadAll(r.Body)
			if err != nil {
				WriteProblem(w, r, http.StatusRequestEntityTooLarge, "request body too large")
				return
			}
			r.Body = io.NopCloser(bytes.NewReader(body))
			h := sha256.Sum256(append([]byte(r.Method+" "+r.URL.Path+"\n"), body...))
			hash = h[:]
			if s.replay(w, r, run, key, hash) {
				return
			}
		}
		if run.Status != store.RunStatusBooting && run.Status != store.RunStatusTesting {
			WriteProblem(w, r, http.StatusConflict, fmt.Sprintf("the run is %s", run.Status))
			return
		}
		ctx := withRun(r.Context(), run)
		if hash == nil {
			next.ServeHTTP(w, r.WithContext(ctx))
			return
		}
		rec := &recorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(rec, r.WithContext(ctx))
		if rec.status >= http.StatusInternalServerError {
			return // a retry should try again
		}
		if err := s.Store.SaveRunnerRequest(ctx, store.SaveRunnerRequestParams{
			OrgID: run.OrgID, RunID: run.ID, Key: key, RequestHash: hash,
			Status: int32(rec.status), ContentType: rec.Header().Get("Content-Type"), Body: rec.body.Bytes(), //nolint:gosec // an HTTP status fits
		}); err != nil {
			s.Log.ErrorContext(ctx, "save runner response", "error", err, "run", run.ID)
		}
	})
}

// runOfToken returns the run the request's bearer token belongs to, or
// writes 401 (no or unknown token) or 404 (another run's path).
func (s *Server) runOfToken(w http.ResponseWriter, r *http.Request) (store.Run, bool) {
	tok, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	if !ok || tok == "" {
		WriteProblem(w, r, http.StatusUnauthorized, "run token required")
		return store.Run{}, false
	}
	run, err := s.Store.GetRunByToken(r.Context(), token.Hash(tok))
	if errors.Is(err, store.ErrNotFound) {
		WriteProblem(w, r, http.StatusUnauthorized, "invalid or expired run token")
		return store.Run{}, false
	}
	if err != nil {
		s.Log.ErrorContext(r.Context(), "load run token", "error", err)
		InternalError(w, r)
		return store.Run{}, false
	}
	if id, err := uuid.Parse(r.PathValue("run_id")); err != nil || id != run.ID {
		WriteProblem(w, r, http.StatusNotFound, "no such run") // a token opens its own run only
		return store.Run{}, false
	}
	return run, true
}

// replay writes the stored response to a repeated Idempotency-Key and
// reports whether it did (or refused a different body under the same key).
func (s *Server) replay(w http.ResponseWriter, r *http.Request, run store.Run, key string, hash []byte) bool {
	prev, err := s.Store.GetRunnerRequest(r.Context(), store.GetRunnerRequestParams{RunID: run.ID, Key: key})
	if errors.Is(err, store.ErrNotFound) {
		return false
	}
	if err != nil {
		s.Log.ErrorContext(r.Context(), "load runner request", "error", err, "run", run.ID)
		InternalError(w, r)
		return true
	}
	if !bytes.Equal(prev.RequestHash, hash) {
		WriteProblem(w, r, http.StatusUnprocessableEntity, "Idempotency-Key was already used for a different request")
		return true
	}
	if prev.ContentType != "" {
		w.Header().Set("Content-Type", prev.ContentType)
	}
	w.Header().Set(replayedHeader, "true")
	w.WriteHeader(int(prev.Status))
	_, _ = w.Write(prev.Body) // the client went away if this fails
	return true
}

// recorder passes a response through and keeps a copy.
type recorder struct {
	http.ResponseWriter
	status int
	body   bytes.Buffer
}

// WriteHeader records the status.
func (r *recorder) WriteHeader(status int) {
	r.status = status
	r.ResponseWriter.WriteHeader(status)
}

// Write records the body.
func (r *recorder) Write(b []byte) (int, error) {
	r.body.Write(b)
	return r.ResponseWriter.Write(b)
}

// runKey is the context key for the run a runner request acts on.
type runKey struct{}

func withRun(ctx context.Context, run store.Run) context.Context {
	return context.WithValue(ctx, runKey{}, run)
}

// runFrom returns the run set by runnerAuth.
func runFrom(ctx context.Context) (store.Run, bool) {
	run, ok := ctx.Value(runKey{}).(store.Run)
	return run, ok
}

// tokenRun returns the run of a runner operation. The guard refuses runner
// operations without one, so a missing one is a server bug.
func tokenRun(ctx context.Context) (store.Run, error) {
	run, ok := runFrom(ctx)
	if !ok {
		return store.Run{}, errors.New("api: no run on a runner operation")
	}
	return run, nil
}
