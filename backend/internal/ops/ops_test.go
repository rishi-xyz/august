package ops

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"testing"

	"github.com/august-dev/august/backend/internal/testutil"
)

func probe(err error) func(context.Context) error {
	return func(context.Context) error { return err }
}

func TestReady(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		checks []Check
		want   Readiness
	}{
		{name: "no checks", want: Readiness{Status: StatusOK, Checks: []CheckResult{}}},
		{
			name:   "all pass",
			checks: []Check{{Name: "db", Probe: probe(nil)}, {Name: "s3", Probe: probe(nil)}},
			want:   Readiness{Status: StatusOK, Checks: []CheckResult{{Name: "db", Status: StatusOK}, {Name: "s3", Status: StatusOK}}},
		},
		{
			name:   "one fails",
			checks: []Check{{Name: "db", Probe: probe(errors.New("conn refused"))}, {Name: "s3", Probe: probe(nil)}},
			want: Readiness{Status: StatusUnavailable, Checks: []CheckResult{
				{Name: "db", Status: StatusUnavailable, Error: "conn refused"}, {Name: "s3", Status: StatusOK},
			}},
		},
		{
			name: "probe gets a deadline",
			checks: []Check{{Name: "slow", Probe: func(ctx context.Context) error {
				if _, ok := ctx.Deadline(); !ok {
					return errors.New("no deadline")
				}
				return nil
			}}},
			want: Readiness{Status: StatusOK, Checks: []CheckResult{{Name: "slow", Status: StatusOK}}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, _ := json.Marshal(Ready(t.Context(), tt.checks))
			want, _ := json.Marshal(tt.want)
			if string(got) != string(want) {
				t.Errorf("Ready() = %s, want %s", got, want)
			}
		})
	}
}

func TestHandler(t *testing.T) {
	t.Parallel()
	metrics := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("m 1\n")) })
	healthy := NewHandler([]Check{{Name: "db", Probe: probe(nil)}}, metrics)
	broken := NewHandler([]Check{{Name: "db", Probe: probe(errors.New("down"))}}, metrics)

	tests := []struct {
		name     string
		h        http.Handler
		method   string
		path     string
		wantCode int
		wantBody string
	}{
		{name: "livez", h: broken, method: http.MethodGet, path: "/livez", wantCode: 200, wantBody: "ok\n"},
		{name: "readyz ok", h: healthy, method: http.MethodGet, path: "/readyz", wantCode: 200, wantBody: `{"status":"ok","checks":[{"name":"db","status":"ok"}]}` + "\n"},
		{name: "readyz down", h: broken, method: http.MethodGet, path: "/readyz", wantCode: 503, wantBody: `{"status":"unavailable","checks":[{"name":"db","status":"unavailable","error":"down"}]}` + "\n"},
		{name: "metrics", h: healthy, method: http.MethodGet, path: "/metrics", wantCode: 200, wantBody: "m 1\n"},
		{name: "wrong method", h: healthy, method: http.MethodPost, path: "/readyz", wantCode: 405},
		{name: "unknown path", h: healthy, method: http.MethodGet, path: "/debug/pprof/", wantCode: 404},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			testutil.ServeAndCheck(t, tt.h, tt.method, tt.path, tt.wantCode, tt.wantBody)
		})
	}
}
