package results

import (
	"errors"
	"testing"

	"github.com/august-dev/august/backend/internal/store"
	"github.com/august-dev/august/backend/internal/testutil"
)

func TestAtLeast(t *testing.T) {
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
		if got := atLeast(tt.s, tt.minimum); got != tt.want {
			t.Errorf("atLeast(%s, %s) = %v", tt.s, tt.minimum, got)
		}
	}
}

// TestRecordFailsOnNewFindingsOnly: a run fails on new findings at least as
// severe as failOn; one the repository already had does not fail it.
func TestRecordFailsOnNewFindingsOnly(t *testing.T) {
	t.Parallel()
	db := testutil.NewStore(t)
	q := testutil.NewInserter(t, db)
	f := testutil.NewFixture(t, db, "acme", 1)
	svc := New(db, q)
	newRun := func() store.Run {
		run, err := db.CreateRun(t.Context(), f.PushRun())
		if err != nil {
			t.Fatal(err)
		}
		for _, to := range []store.RunStatus{store.RunStatusBooting, store.RunStatusTesting} {
			if run, err = testutil.Move(t, db, q, run, to); err != nil {
				t.Fatal(err)
			}
		}
		return run
	}
	high := Finding{Phase: store.PhaseFlows, Kind: store.FindingKindBug, Severity: store.SeverityHigh, Title: "Checkout fails", Fingerprint: "fp-1", Confidence: 1}
	low := high
	low.Severity, low.Fingerprint = store.SeverityLow, "fp-2"

	for _, tt := range []struct {
		name     string
		findings []Finding
		want     Outcome
	}{
		{"new high", []Finding{high}, Outcome{Status: store.RunStatusFailed, Findings: 1, NewFindings: 1}},
		{"same high again, new low", []Finding{high, low}, Outcome{Status: store.RunStatusPassed, Findings: 2, NewFindings: 1}},
		{"nothing", nil, Outcome{Status: store.RunStatusPassed}},
	} {
		got, err := svc.Record(t.Context(), newRun(), tt.findings, DefaultFailOn)
		if err != nil || got != tt.want {
			t.Errorf("%s: %+v, %v; want %+v", tt.name, got, err, tt.want)
		}
	}

	bad := high
	bad.Confidence = 2
	if _, err := svc.Record(t.Context(), newRun(), []Finding{bad}, DefaultFailOn); !errors.Is(err, ErrInvalid) {
		t.Errorf("confidence 2: %v", err)
	}
	if _, err := svc.Record(t.Context(), newRun(), nil, "severe"); !errors.Is(err, ErrInvalid) {
		t.Errorf("unknown fail_on: %v", err)
	}
}
