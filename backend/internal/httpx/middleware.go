package httpx

import (
	"crypto/rand"
	"fmt"
	"log/slog"
	"net/http"
	"net/netip"
	"runtime/debug"
	"time"

	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"

	"github.com/august-dev/august/backend/internal/telemetry"
)

// RequestIDHeader carries the request ID in both directions.
const RequestIDHeader = "X-Request-ID"

// maxRequestIDLen bounds an accepted incoming request ID.
const maxRequestIDLen = 128

// Options configures Wrap.
type Options struct {
	// Log receives access logs and recovered panics.
	Log *slog.Logger
	// Telemetry supplies the tracer, meter and propagator for request spans.
	Telemetry *telemetry.Telemetry
	// Operation names the server in spans and metrics, e.g. "api".
	Operation string
	// OnPanic writes the response after a handler panics, e.g. a 500 problem.
	OnPanic http.HandlerFunc
	// TrustedProxies may set X-Forwarded-For (ClientIP).
	TrustedProxies []netip.Prefix
}

// Wrap applies the standard middleware chain to h, outermost first:
// request ID → OpenTelemetry trace → client IP → access log → recover
// (.docs/03-architecture/control-plane.md). The access log sits outside recover
// so a request that panics is still logged, with its 500. Auth and RBAC sit
// inside, per route.
func Wrap(h http.Handler, o Options) http.Handler {
	h = recoverPanics(h, o.Log, o.OnPanic)
	h = accessLog(h, o.Log)
	h = clientIP(h, o.TrustedProxies)
	h = otelhttp.NewHandler(h, o.Operation,
		otelhttp.WithTracerProvider(o.Telemetry.Tracer),
		otelhttp.WithMeterProvider(o.Telemetry.Meter),
		otelhttp.WithPropagators(o.Telemetry.Propagator),
	)
	return requestID(h)
}

// requestID reuses a well-formed incoming X-Request-ID or generates one, stores
// it in the request context and echoes it on the response.
func requestID(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := r.Header.Get(RequestIDHeader)
		if !validRequestID(id) {
			id = rand.Text()
		}
		w.Header().Set(RequestIDHeader, id)
		next.ServeHTTP(w, r.WithContext(telemetry.WithRequestID(r.Context(), id)))
	})
}

// validRequestID accepts 1–128 characters from [A-Za-z0-9._:-], so a client
// cannot inject newlines or control characters into logs.
func validRequestID(id string) bool {
	if id == "" || len(id) > maxRequestIDLen {
		return false
	}
	for _, c := range []byte(id) {
		ok := c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' ||
			c == '.' || c == '_' || c == ':' || c == '-'
		if !ok {
			return false
		}
	}
	return true
}

// recoverPanics turns a handler panic into a logged error and the onPanic
// response, so one bad request cannot crash the server. http.ErrAbortHandler
// is re-panicked, as net/http expects.
func recoverPanics(next http.Handler, log *slog.Logger, onPanic http.HandlerFunc) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer handlePanic(w, r, log, onPanic)
		next.ServeHTTP(w, r)
	})
}

// handlePanic is deferred by recoverPanics; recover only works when called
// directly by the deferred function.
func handlePanic(w http.ResponseWriter, r *http.Request, log *slog.Logger, onPanic http.HandlerFunc) {
	v := recover()
	if v == nil {
		return
	}
	if v == http.ErrAbortHandler { //nolint:errorlint // sentinel compared by identity, as net/http does
		panic(v)
	}
	log.ErrorContext(r.Context(), "handler panic",
		slog.String("panic", fmt.Sprint(v)), slog.String("stack", string(debug.Stack())))
	onPanic(w, r)
}

// accessLog writes one structured line per request. It logs the route pattern,
// never the raw path or query, which may hold IDs or tokens.
func accessLog(next http.Handler, log *slog.Logger) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(rec, r)

		level := slog.LevelInfo
		if rec.status >= http.StatusInternalServerError {
			level = slog.LevelError
		}
		log.LogAttrs(r.Context(), level, "http request",
			slog.String("method", r.Method),
			slog.String("route", r.Pattern),
			slog.Int("status", rec.status),
			slog.Int64("bytes", rec.bytes),
			telemetry.Duration("duration", time.Since(start)),
		)
	})
}

// statusRecorder captures the status code and body size written by a handler.
type statusRecorder struct {
	http.ResponseWriter
	status      int
	bytes       int64
	wroteHeader bool
}

// WriteHeader records the first status code and forwards it.
func (s *statusRecorder) WriteHeader(code int) {
	if !s.wroteHeader {
		s.status, s.wroteHeader = code, true
	}
	s.ResponseWriter.WriteHeader(code)
}

// Write counts body bytes and forwards them.
func (s *statusRecorder) Write(b []byte) (int, error) {
	s.wroteHeader = true
	n, err := s.ResponseWriter.Write(b)
	s.bytes += int64(n)
	return n, err
}

// Unwrap exposes the underlying writer to http.ResponseController.
func (s *statusRecorder) Unwrap() http.ResponseWriter { return s.ResponseWriter }
