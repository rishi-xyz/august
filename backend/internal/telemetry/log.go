// Package telemetry sets up structured logging (and, later, OpenTelemetry
// tracing and metrics) for the control-plane binaries.
package telemetry

import (
	"io"
	"log/slog"
)

// NewLogger returns a JSON slog.Logger writing to w at the given level, tagged
// with the service name so logs from api and worker can be told apart.
func NewLogger(w io.Writer, level slog.Level, service string) *slog.Logger {
	h := slog.NewJSONHandler(w, &slog.HandlerOptions{Level: level})
	return slog.New(h).With(slog.String("service", service))
}
