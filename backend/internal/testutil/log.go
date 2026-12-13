// Package testutil holds test helpers shared by backend packages (rule R2).
package testutil

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"strings"
	"sync"
	"testing"

	"github.com/august-dev/august/backend/internal/telemetry"
)

// LogBuffer is a concurrency-safe sink for JSON log lines written during a test.
type LogBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

// Write appends p; it is safe to call from several goroutines.
func (b *LogBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

// String returns everything written so far.
func (b *LogBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

// Lines decodes every JSON log line written so far, failing the test on bad JSON.
func (b *LogBuffer) Lines(t testing.TB) []map[string]any {
	t.Helper()
	var out []map[string]any
	for line := range strings.Lines(b.String()) {
		var m map[string]any
		if err := json.Unmarshal([]byte(line), &m); err != nil {
			t.Fatalf("log line is not JSON: %q: %v", line, err)
		}
		out = append(out, m)
	}
	return out
}

// Find returns the first log line whose msg is msg, failing the test if none is found.
func (b *LogBuffer) Find(t testing.TB, msg string) map[string]any {
	t.Helper()
	for _, l := range b.Lines(t) {
		if l["msg"] == msg {
			return l
		}
	}
	t.Fatalf("no log line with msg %q in:\n%s", msg, b.String())
	return nil
}

// NewLogger returns a production-shaped logger (telemetry.NewLogger, debug
// level, service "test") writing to a fresh LogBuffer.
func NewLogger() (*slog.Logger, *LogBuffer) {
	b := &LogBuffer{}
	return telemetry.NewLogger(b, slog.LevelDebug, "test"), b
}
