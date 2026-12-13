package httpx

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/august-dev/august/backend/internal/telemetry"
	"github.com/august-dev/august/backend/internal/testutil"
)

// newChain wraps a mux holding route with the full middleware chain.
func newChain(t *testing.T, route string, h http.HandlerFunc) (http.Handler, *testutil.LogBuffer) {
	t.Helper()
	log, logs := testutil.NewLogger()
	mux := http.NewServeMux()
	mux.Handle(route, h)
	onPanic := func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "recovered", http.StatusInternalServerError)
	}
	return Wrap(mux, Options{Log: log, Telemetry: testutil.NewTelemetry(t), Operation: "test", OnPanic: onPanic}), logs
}

func TestWrapRequestID(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name     string
		incoming string
		wantSame bool
	}{
		{name: "generated when absent"},
		{name: "kept when well formed", incoming: "abc-123_x.y:z", wantSame: true},
		{name: "replaced when it holds a newline", incoming: "evil\nlog line"},
		{name: "replaced when too long", incoming: strings.Repeat("a", maxRequestIDLen+1)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var seen string
			h, logs := newChain(t, "GET /runs/{id}", func(_ http.ResponseWriter, r *http.Request) {
				seen = telemetry.RequestID(r.Context())
			})
			req := httptest.NewRequest(http.MethodGet, "/runs/r1?token=secret", nil)
			if tt.incoming != "" {
				req.Header.Set(RequestIDHeader, tt.incoming)
			}
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)

			got := rec.Header().Get(RequestIDHeader)
			if got == "" || got != seen {
				t.Fatalf("response id %q, handler id %q: want equal and non-empty", got, seen)
			}
			if tt.wantSame != (got == tt.incoming) {
				t.Errorf("id = %q, incoming %q, wantSame %v", got, tt.incoming, tt.wantSame)
			}
			line := logs.Find(t, "http request")
			if line["request_id"] != got {
				t.Errorf("access log request_id = %v, want %q", line["request_id"], got)
			}
		})
	}
}

func TestWrapAccessLogAndTrace(t *testing.T) {
	t.Parallel()
	h, logs := newChain(t, "POST /runs/{id}", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusTeapot)
		_, _ = io.WriteString(w, "short and stout")
	})
	req := httptest.NewRequest(http.MethodPost, "/runs/r1?token=secret", nil)
	req.Header.Set("traceparent", "00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	line := logs.Find(t, "http request")
	want := map[string]any{
		"method": "POST", "route": "POST /runs/{id}", "status": float64(http.StatusTeapot),
		"bytes": float64(len("short and stout")), "level": "INFO",
		"trace_id": "4bf92f3577b34da6a3ce929d0e0e4736", // continued from the incoming traceparent
	}
	for k, v := range want {
		if line[k] != v {
			t.Errorf("access log %s = %v, want %v", k, line[k], v)
		}
	}
	if strings.Contains(logs.String(), "secret") {
		t.Error("access log leaked the query string")
	}
}

func TestWrapRecoversPanics(t *testing.T) {
	t.Parallel()
	h, logs := newChain(t, "GET /boom", func(http.ResponseWriter, *http.Request) { panic("kaboom") })
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/boom", nil))

	if rec.Code != http.StatusInternalServerError || !strings.Contains(rec.Body.String(), "recovered") {
		t.Fatalf("got %d %q, want the OnPanic 500 response", rec.Code, rec.Body.String())
	}
	p := logs.Find(t, "handler panic")
	if p["panic"] != "kaboom" || p["request_id"] == nil || !strings.Contains(p["stack"].(string), "goroutine") {
		t.Errorf("panic log = %v", p)
	}
	if a := logs.Find(t, "http request"); a["level"] != "ERROR" || a["status"] != float64(500) {
		t.Errorf("access log = %v, want ERROR with status 500", a)
	}
}

func TestRecoverRepanicsAbortHandler(t *testing.T) {
	t.Parallel()
	log, _ := testutil.NewLogger()
	h := recoverPanics(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { panic(http.ErrAbortHandler) }), log,
		func(http.ResponseWriter, *http.Request) { t.Error("OnPanic must not run for ErrAbortHandler") })
	defer func() {
		if v := recover(); v != http.ErrAbortHandler { //nolint:errorlint // identity check, as net/http does
			t.Errorf("recovered %v, want http.ErrAbortHandler", v)
		}
	}()
	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/", nil))
}

func TestStatusRecorderUnwrap(t *testing.T) {
	t.Parallel()
	rec := httptest.NewRecorder()
	if err := http.NewResponseController(&statusRecorder{ResponseWriter: rec}).Flush(); err != nil {
		t.Fatalf("Flush through statusRecorder: %v", err)
	}
	if !rec.Flushed {
		t.Error("underlying writer was not flushed")
	}
}
