// Package ops serves the internal operations endpoints of a control-plane
// process: liveness, readiness with dependency checks, and Prometheus metrics.
// They listen on a separate address from the public API (config.OpsAddr) and
// are infrastructure, not part of the product contract in api/openapi.yaml.
package ops

import (
	"context"
	"encoding/json"
	"net/http"
	"sync"
	"time"
)

// checkTimeout bounds each readiness check, so one hung dependency cannot stall the probe.
const checkTimeout = 2 * time.Second

// Readiness status values.
const (
	StatusOK          = "ok"
	StatusUnavailable = "unavailable"
)

// Check is one readiness dependency, e.g. the database.
type Check struct {
	// Name identifies the dependency in the readiness report.
	Name string
	// Probe returns nil when the dependency can serve traffic.
	Probe func(ctx context.Context) error
}

// CheckResult is the outcome of one Check.
type CheckResult struct {
	Name   string `json:"name"`
	Status string `json:"status"`
	Error  string `json:"error,omitempty"`
}

// Readiness is the /readyz report: ok only when every check passes.
type Readiness struct {
	Status string        `json:"status"`
	Checks []CheckResult `json:"checks"`
}

// Ready runs every check concurrently, each under checkTimeout, and reports
// the results in the order the checks were given.
func Ready(ctx context.Context, checks []Check) Readiness {
	results := make([]CheckResult, len(checks))
	var wg sync.WaitGroup
	for i, c := range checks {
		wg.Go(func() {
			cctx, cancel := context.WithTimeout(ctx, checkTimeout)
			defer cancel()
			results[i] = CheckResult{Name: c.Name, Status: StatusOK}
			if err := c.Probe(cctx); err != nil {
				results[i].Status, results[i].Error = StatusUnavailable, err.Error()
			}
		})
	}
	wg.Wait()

	r := Readiness{Status: StatusOK, Checks: results}
	for _, res := range results {
		if res.Status != StatusOK {
			r.Status = StatusUnavailable
		}
	}
	return r
}

// NewHandler serves GET /livez, GET /readyz (200 or 503) and GET /metrics.
func NewHandler(checks []Check, metrics http.Handler) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /livez", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		_, _ = w.Write([]byte("ok\n"))
	})
	mux.HandleFunc("GET /readyz", func(w http.ResponseWriter, r *http.Request) {
		rep := Ready(r.Context(), checks)
		code := http.StatusOK
		if rep.Status != StatusOK {
			code = http.StatusServiceUnavailable
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(code)
		_ = json.NewEncoder(w).Encode(rep)
	})
	mux.Handle("GET /metrics", metrics)
	return mux
}
