package testutil

import (
	"testing"

	"github.com/august-dev/august/backend/internal/telemetry"
)

// NewTelemetry returns providers with no exporter (spans are created, not
// sent), shut down when the test ends.
func NewTelemetry(t testing.TB) *telemetry.Telemetry {
	t.Helper()
	tel, err := telemetry.Setup(t.Context(), telemetry.Options{Service: "test", Environment: "local"})
	if err != nil {
		t.Fatalf("telemetry.Setup: %v", err)
	}
	t.Cleanup(func() {
		if err := tel.Shutdown(t.Context()); err != nil {
			t.Errorf("telemetry shutdown: %v", err)
		}
	})
	return tel
}
