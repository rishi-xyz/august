package results

import (
	"errors"
	"slices"
	"testing"

	"github.com/google/uuid"

	"github.com/august-dev/august/backend/internal/store"
	"github.com/august-dev/august/backend/internal/testutil"
)

// TestRecordHandsOnToTriage: results move a testing run to triaging with
// its fail_on kept, one finding per fingerprint; a booting run needs a
// blocker, which ends it as blocked.
func TestRecordHandsOnToTriage(t *testing.T) {
	t.Parallel()
	db := testutil.NewStore(t)
	q := testutil.NewInserter(t, db)
	f := testutil.NewFixture(t, db, "acme", 1)
	svc := New(db, q)
	newRun := func(to ...store.RunStatus) store.Run {
		run, err := db.CreateRun(t.Context(), f.PushRun())
		if err != nil {
			t.Fatal(err)
		}
		for _, s := range to {
			if run, err = testutil.Move(t, db, q, run, s); err != nil {
				t.Fatal(err)
			}
		}
		return run
	}
	high := Finding{Phase: store.PhaseFlows, Kind: store.FindingKindBug, Severity: store.SeverityHigh, Title: "Checkout fails", Fingerprint: "fp-1", Confidence: 1}
	low := high
	low.Severity, low.Fingerprint = store.SeverityLow, "fp-2"

	run := newRun(store.RunStatusBooting, store.RunStatusTesting)
	got, err := svc.Record(t.Context(), run, []Finding{low, high, low}, store.SeverityMedium)
	if err != nil || got != (Outcome{Status: store.RunStatusTriaging, Findings: 2, NewFindings: 2}) {
		t.Fatalf("Record = %+v, %v", got, err)
	}
	if r := testutil.Reload(t, db, run); r.FailOn == nil || *r.FailOn != store.SeverityMedium {
		t.Errorf("fail_on kept for triage: %+v", r.FailOn)
	}

	booting := newRun(store.RunStatusBooting)
	if _, err := svc.Record(t.Context(), booting, []Finding{high}, DefaultFailOn); !errors.Is(err, ErrNotReady) {
		t.Errorf("results while booting without a blocker: %v", err)
	}
	blocker := high
	blocker.Phase, blocker.Kind, blocker.Fingerprint = store.PhaseBoot, store.FindingKindBlocker, "fp-boot"
	if got, err := svc.Record(t.Context(), booting, []Finding{blocker}, DefaultFailOn); err != nil || got.Status != store.RunStatusBlocked {
		t.Errorf("a blocker while booting: %+v, %v", got, err)
	}

	for name, bad := range map[string]func(*Finding){
		"confidence 2":         func(f *Finding) { f.Confidence = 2 },
		"more failures":        func(f *Finding) { f.Reproduction = &Reproduction{Attempts: 1, Failures: 2} },
		"no replays":           func(f *Finding) { f.Reproduction = &Reproduction{} },
		"too many replays":     func(f *Finding) { f.Reproduction = &Reproduction{Attempts: maxReplays + 1} },
		"another run evidence": func(f *Finding) { f.Evidence = []uuid.UUID{uuid.New()} },
	} {
		f := high
		bad(&f)
		if _, err := svc.Record(t.Context(), newRun(store.RunStatusBooting, store.RunStatusTesting), []Finding{f}, DefaultFailOn); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, err := svc.Record(t.Context(), newRun(store.RunStatusBooting, store.RunStatusTesting), nil, "severe"); !errors.Is(err, ErrInvalid) {
		t.Errorf("unknown fail_on: %v", err)
	}
}

func TestMerge(t *testing.T) {
	t.Parallel()
	a, b, c := uuid.New(), uuid.New(), uuid.New()
	low := Finding{Severity: store.SeverityLow, Title: "low", Fingerprint: "x", Evidence: []uuid.UUID{a, b}, Reproduction: &Reproduction{Attempts: 6, Failures: 6}}
	high := Finding{Severity: store.SeverityHigh, Title: "high", Fingerprint: "x", Evidence: []uuid.UUID{b, c}, Reproduction: &Reproduction{Attempts: 6, Failures: 1}}
	other := Finding{Severity: store.SeverityCritical, Title: "other", Fingerprint: "y"}
	got := merge([]Finding{low, other, high, low})
	if len(got) != 2 || got[0].Title != "high" || got[1].Title != "other" {
		t.Fatalf("merge = %+v; want the high report of x, then y", got)
	}
	if !slices.Equal(got[0].Evidence, []uuid.UUID{b, c, a}) {
		t.Errorf("evidence = %v; want every report's, once", got[0].Evidence)
	}
	if r := got[0].Reproduction; r == nil || *r != (Reproduction{Attempts: maxReplays, Failures: maxReplays}) {
		t.Errorf("replays = %+v; want the sum, capped", r)
	}
	if len(merge(nil)) != 0 {
		t.Error("merge(nil) must be empty")
	}
}
