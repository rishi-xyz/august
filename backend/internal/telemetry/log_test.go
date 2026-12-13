package telemetry

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"testing"
	"time"

	"go.opentelemetry.io/otel/trace"
)

func TestNewLogger(t *testing.T) {
	t.Parallel()
	traceID, _ := trace.TraceIDFromHex("4bf92f3577b34da6a3ce929d0e0e4736")
	spanID, _ := trace.SpanIDFromHex("00f067aa0ba902b7")
	traced := trace.ContextWithSpanContext(context.Background(), trace.NewSpanContext(trace.SpanContextConfig{
		TraceID: traceID, SpanID: spanID, TraceFlags: trace.FlagsSampled,
	}))

	tests := []struct {
		name string
		ctx  context.Context
		want map[string]any // nil value: key must be absent
	}{
		{
			name: "no context fields",
			ctx:  context.Background(),
			want: map[string]any{"msg": "hello", "service": "api", "run_id": "r1", "level": "INFO", "trace_id": nil, "request_id": nil},
		},
		{
			name: "trace and request id from context",
			ctx:  WithRequestID(traced, "req-7"),
			want: map[string]any{
				"msg": "hello", "trace_id": "4bf92f3577b34da6a3ce929d0e0e4736",
				"span_id": "00f067aa0ba902b7", "request_id": "req-7",
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var buf bytes.Buffer
			log := NewLogger(&buf, slog.LevelInfo, "api").With(slog.String("run_id", "r1"))
			log.DebugContext(tt.ctx, "hidden")
			log.InfoContext(tt.ctx, "hello")

			var line map[string]any
			if err := json.Unmarshal(buf.Bytes(), &line); err != nil {
				t.Fatalf("want exactly one JSON line, got %q: %v", buf.String(), err)
			}
			for k, want := range tt.want {
				got, present := line[k]
				if want == nil && present {
					t.Errorf("field %s = %v, want absent", k, got)
				} else if want != nil && got != want {
					t.Errorf("field %s = %v, want %v", k, got, want)
				}
			}
		})
	}
}

func TestDuration(t *testing.T) {
	t.Parallel()
	if a := Duration("took", 1500*time.Microsecond); a.Key != "took_ms" || a.Value.Float64() != 1.5 {
		t.Errorf("Duration() = %v, want took_ms=1.5", a)
	}
}

func TestRequestIDMissing(t *testing.T) {
	t.Parallel()
	if got := RequestID(context.Background()); got != "" {
		t.Errorf("RequestID() = %q, want empty", got)
	}
}
