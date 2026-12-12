package telemetry

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"testing"
)

func TestNewLogger(t *testing.T) {
	t.Parallel()
	var buf bytes.Buffer
	log := NewLogger(&buf, slog.LevelInfo, "api")

	log.Debug("hidden")
	log.Info("hello", slog.String("run_id", "r1"))

	var line map[string]any
	if err := json.Unmarshal(buf.Bytes(), &line); err != nil {
		t.Fatalf("want exactly one JSON line, got %q: %v", buf.String(), err)
	}
	for k, want := range map[string]string{"msg": "hello", "service": "api", "run_id": "r1", "level": "INFO"} {
		if line[k] != want {
			t.Errorf("field %s = %v, want %q", k, line[k], want)
		}
	}
}
