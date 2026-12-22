package triage

import (
	"errors"
	"slices"
	"testing"

	"github.com/google/uuid"

	"github.com/august-dev/august/backend/internal/results"
	"github.com/august-dev/august/backend/internal/store"
	"github.com/august-dev/august/backend/internal/testutil"
)

// user is the person who decides.
func (e env) user(t *testing.T) uuid.UUID {
	t.Helper()
	u, err := e.db.UpsertUserByEmail(t.Context(), "dev@example.com")
	if err != nil {
		t.Fatal(err)
	}
	return u.ID
}

// decide applies status and scope to f, with a reason.
func (e env) decide(t *testing.T, f store.Finding, status store.FindingStatus, scope Scope) {
	t.Helper()
	d := Decision{OrgID: f.OrgID, UserID: e.user(t), Findings: []uuid.UUID{f.ID}, Status: status, Scope: scope, Reason: "by design"}
	if err := Decide(t.Context(), e.db, d); err != nil {
		t.Fatalf("decide %s %s: %v", status, scope, err)
	}
}

// inbox lists the fingerprints of the org's current findings in status.
func (e env) inbox(t *testing.T, status store.FindingStatus) []string {
	t.Helper()
	rows, err := e.db.ListInbox(t.Context(), store.ListInboxParams{OrgID: e.fx.Org.ID, Status: status, MaxFindings: 10})
	if err != nil {
		t.Fatal(err)
	}
	out := []string{}
	for _, r := range rows {
		out = append(out, r.Finding.Fingerprint)
	}
	return out
}

// TestAcknowledgeCarriesOver: later runs know an acknowledged finding, which
// still fails them; reopening it ends that.
func TestAcknowledgeCarriesOver(t *testing.T) {
	t.Parallel()
	e := newEnv(t, "")
	known := bug("fp-1", store.SeverityHigh)
	_, first := e.run(t, e.prRun(), store.SeverityHigh, known)
	e.decide(t, first["fp-1"], store.FindingStatusAcknowledged, "")
	run, second := e.run(t, e.prRun(), store.SeverityHigh, known)
	wantStatus(t, run, store.RunStatusFailed)
	if got := second["fp-1"].Status; got != store.FindingStatusAcknowledged {
		t.Errorf("in the next run it is %s, want acknowledged", got)
	}
	e.decide(t, second["fp-1"], store.FindingStatusOpen, "")
	if _, third := e.run(t, e.prRun(), store.SeverityHigh, known); third["fp-1"].Status != store.FindingStatusOpen {
		t.Errorf("after reopening it is %s, want open", third["fp-1"].Status)
	}
}

// TestNotABugScopes: "this run" ends with the run; "this finding" hides it in
// earlier and later runs until it is reopened.
func TestNotABugScopes(t *testing.T) {
	t.Parallel()
	e := newEnv(t, "")
	wrong := bug("fp-1", store.SeverityHigh)
	r1, first := e.run(t, e.prRun(), store.SeverityHigh, wrong)
	e.decide(t, first["fp-1"], store.FindingStatusNotABug, ScopeRun)
	r2, second := e.run(t, e.prRun(), store.SeverityHigh, wrong)
	wantStatus(t, r2, store.RunStatusFailed)

	e.decide(t, first["fp-1"], store.FindingStatusOpen, "")
	e.decide(t, second["fp-1"], store.FindingStatusNotABug, ScopeFinding)
	if _, first = e.load(t, r1); first["fp-1"].Status != store.FindingStatusNotABug || first["fp-1"].SuppressionID == nil {
		t.Errorf("the earlier run's finding = %s", first["fp-1"].Status)
	}
	r3, third := e.run(t, e.prRun(), store.SeverityHigh, wrong)
	wantStatus(t, r3, store.RunStatusPassed)

	e.decide(t, third["fp-1"], store.FindingStatusOpen, "")
	if _, first = e.load(t, r1); first["fp-1"].Status != store.FindingStatusOpen || first["fp-1"].SuppressionID != nil {
		t.Errorf("after reopening, the earlier run's finding = %s", first["fp-1"].Status)
	}
	r4, _ := e.run(t, e.prRun(), store.SeverityHigh, wrong)
	wantStatus(t, r4, store.RunStatusFailed)
}

// TestNotABugFlow: a flow's scope hides whatever is found in that flow, also
// for several of its findings at once, and nothing else.
func TestNotABugFlow(t *testing.T) {
	t.Parallel()
	e := newEnv(t, "")
	flow, err := e.db.UpsertFlow(t.Context(), store.UpsertFlowParams{OrgID: e.fx.Org.ID, RepoID: e.fx.Repo.ID, Name: "Cart", Slug: "cart", Origin: store.FlowOriginExplored})
	if err != nil {
		t.Fatal(err)
	}
	in := func(fp string) results.Finding {
		f := bug(fp, store.SeverityHigh)
		f.Location = []byte(`{"flow_id":"` + flow.ID.String() + `"}`)
		return f
	}
	_, fs := e.run(t, e.prRun(), store.SeverityHigh, in("fp-1"), in("fp-2"), bug("fp-3", store.SeverityHigh))
	d := Decision{
		OrgID: e.fx.Org.ID, UserID: e.user(t), Findings: []uuid.UUID{fs["fp-1"].ID, fs["fp-2"].ID, fs["fp-3"].ID},
		Status: store.FindingStatusNotABug, Scope: ScopeFlow, Reason: "a demo flow",
	}
	if err := Decide(t.Context(), e.db, d); !errors.Is(err, ErrInvalid) {
		t.Errorf("fp-3 was not found in a flow: %v", err)
	}
	if got := e.inbox(t, store.FindingStatusOpen); len(got) != 3 {
		t.Fatalf("a refused decision must change nothing; open = %v", got)
	}
	d.Findings = d.Findings[:2]
	if err := Decide(t.Context(), e.db, d); err != nil {
		t.Fatal(err)
	}
	if got := e.inbox(t, store.FindingStatusOpen); len(got) != 1 || got[0] != "fp-3" {
		t.Errorf("open = %v, want fp-3", got)
	}
	sups, err := e.db.ListSuppressions(t.Context(), store.ListSuppressionsParams{OrgID: e.fx.Org.ID, RepoID: e.fx.Repo.ID})
	if err != nil || len(sups) != 1 {
		t.Errorf("suppressions = %+v, %v; want one for both", sups, err)
	}
	run, _ := e.run(t, e.prRun(), store.SeverityHigh, in("fp-new"))
	wantStatus(t, run, store.RunStatusPassed)
}

func TestDecideRefuses(t *testing.T) {
	t.Parallel()
	e := newEnv(t, "")
	run, fs := e.run(t, e.prRun(), store.SeverityHigh, bug("fp-1", store.SeverityHigh))
	good := Decision{OrgID: run.OrgID, UserID: e.user(t), Findings: []uuid.UUID{fs["fp-1"].ID}, Status: store.FindingStatusNotABug, Scope: ScopeFinding, Reason: "r"}
	for name, tt := range map[string]struct {
		edit func(*Decision)
		want error
	}{
		"no findings":          {func(d *Decision) { d.Findings = nil }, ErrInvalid},
		"fixed":                {func(d *Decision) { d.Status = store.FindingStatusFixed }, ErrInvalid},
		"no scope":             {func(d *Decision) { d.Scope = "" }, ErrInvalid},
		"no reason":            {func(d *Decision) { d.Reason = " \n" }, ErrInvalid},
		"NUL in the reason":    {func(d *Decision) { d.Reason = "a\x00" }, ErrInvalid},
		"acknowledge a scope":  {func(d *Decision) { d.Status = store.FindingStatusAcknowledged }, ErrInvalid},
		"another org":          {func(d *Decision) { d.OrgID = uuid.New() }, ErrNoFinding},
		"one does not exist":   {func(d *Decision) { d.Findings = append(d.Findings, uuid.New()) }, ErrNoFinding},
		"a flow it has not":    {func(d *Decision) { d.Scope = ScopeFlow }, ErrInvalid},
		"a scope of ours only": {func(d *Decision) { d.Scope = "path" }, ErrInvalid},
	} {
		d := good
		tt.edit(&d)
		if err := Decide(t.Context(), e.db, d); !errors.Is(err, tt.want) {
			t.Errorf("%s: %v, want %v", name, err, tt.want)
		}
	}
	if _, fs = e.load(t, run); fs["fp-1"].Status != store.FindingStatusOpen {
		t.Errorf("a refused decision changed the finding to %s", fs["fp-1"].Status)
	}
}

// block runs p and ends it with a boot blocker.
func (e env) block(t *testing.T, p store.CreateRunParams, fingerprint string) {
	t.Helper()
	run := testutil.BootRun(t, e.db, e.q, p)
	f := bug(fingerprint, store.SeverityCritical)
	f.Phase, f.Kind = store.PhaseBoot, store.FindingKindBlocker
	if _, err := e.results.Record(t.Context(), run, []results.Finding{f}, store.SeverityHigh); err != nil {
		t.Fatal(err)
	}
}

// TestInboxIsCurrent: the inbox has each problem once, from the newest tested
// run of each branch and pull request; a blocked run does not empty it, and
// a dry run neither adds to it nor hides anything.
func TestInboxIsCurrent(t *testing.T) {
	t.Parallel()
	e := newEnv(t, "")
	want := func(when string, fps ...string) {
		t.Helper()
		if got := e.inbox(t, store.FindingStatusOpen); !slices.Equal(got, fps) {
			t.Errorf("%s: inbox = %v, want %v", when, got, fps)
		}
	}
	e.run(t, e.fx.PushRun(), store.SeverityHigh, bug("fp-1", store.SeverityHigh), bug("fp-2", store.SeverityLow))
	e.run(t, e.prRun(), store.SeverityHigh, bug("fp-1", store.SeverityHigh), bug("fp-3", store.SeverityMedium))
	want("main and a pull request", "fp-1", "fp-3", "fp-2")
	e.run(t, e.prRun(), store.SeverityHigh)
	want("the pull request fixed", "fp-1", "fp-2")

	dry := testutil.DryRun(e.fx.Org.ID, e.fx.Repo.ID, "version: 1\n")
	e.block(t, dry, "fp-dry")
	e.run(t, dry, store.SeverityHigh)
	want("dry runs of a proposal", "fp-1", "fp-2")
	e.block(t, e.fx.PushRun(), "fp-boot")
	want("main blocked", "fp-boot", "fp-1", "fp-2")
	e.run(t, e.fx.PushRun(), store.SeverityHigh, bug("fp-2", store.SeverityLow))
	want("main boots again", "fp-2")
}
