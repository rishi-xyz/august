package store_test

import (
	"testing"

	"github.com/august-dev/august/backend/internal/store"
)

func TestSeverityOrder(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		s, minimum store.Severity
		want       bool
	}{
		{store.SeverityCritical, store.SeverityHigh, true},
		{store.SeverityHigh, store.SeverityHigh, true},
		{store.SeverityMedium, store.SeverityHigh, false},
		{store.SeverityInfo, store.SeverityInfo, true},
		{store.SeverityHigh, store.SeverityCritical, false},
	} {
		if got := tt.s.AtLeast(tt.minimum); got != tt.want {
			t.Errorf("%s.AtLeast(%s) = %v", tt.s, tt.minimum, got)
		}
	}
	if store.SeverityCritical.AtMost(store.SeverityLow) != store.SeverityLow || store.SeverityInfo.AtMost(store.SeverityLow) != store.SeverityInfo {
		t.Error("AtMost must cap at the ceiling and keep anything less severe")
	}
	if store.CompareSeverity(store.SeverityCritical, store.SeverityInfo) >= 0 || store.CompareSeverity(store.SeverityLow, store.SeverityLow) != 0 {
		t.Error("CompareSeverity must sort the most severe first")
	}
}
