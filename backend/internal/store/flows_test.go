package store_test

import (
	"testing"

	"github.com/google/uuid"

	"github.com/august-dev/august/backend/internal/store"
	"github.com/august-dev/august/backend/internal/testutil"
)

// steps are a version's steps.
const steps = `[{"action":"goto","url":"/"}]`

// newVersion stores a version of flow f made by run.
func newVersion(t *testing.T, s *store.Store, run store.Run, f store.Flow, status store.FlowVersionStatus, healedFrom *uuid.UUID) (store.FlowVersion, error) {
	t.Helper()
	return s.CreateFlowVersion(t.Context(), store.CreateFlowVersionParams{
		OrgID: f.OrgID, FlowID: f.ID, Status: status, Steps: []byte(steps), Script: "test()", CreatedFromRunID: &run.ID, HealedFromID: healedFrom,
	})
}

// newFlow creates the flow slug in run's repository with one draft version.
func newFlow(t *testing.T, s *store.Store, run store.Run, slug string) (store.Flow, store.FlowVersion) {
	t.Helper()
	f, err := s.UpsertFlow(t.Context(), store.UpsertFlowParams{OrgID: run.OrgID, RepoID: run.RepoID, Name: slug, Slug: slug, Origin: store.FlowOriginExplored})
	if err != nil {
		t.Fatal(err)
	}
	v, err := newVersion(t, s, run, f, store.FlowVersionStatusDraft, nil)
	if err != nil {
		t.Fatal(err)
	}
	return f, v
}

// approve approves v as user by (nil: no one).
func approve(t *testing.T, s *store.Store, v store.FlowVersion, by *uuid.UUID) error {
	t.Helper()
	_, err := s.ApproveFlowVersion(t.Context(), store.ApproveFlowVersionParams{OrgID: v.OrgID, ID: v.ID, ApprovedBy: by})
	return err
}

// TestFlowVersionRules: what the database itself refuses, whatever the app
// does: rewriting a version or its approval, moving its status backwards,
// two approved versions of a flow, a healed version without a source in
// the same flow.
func TestFlowVersionRules(t *testing.T) {
	t.Parallel()
	url := testutil.NewDatabase(t)
	s := testutil.OpenStore(t, url)
	run := newRun(t, s, newFixture(t, s, "acme", 1))
	f, v1 := newFlow(t, s, run, "sign-up")
	other, _ := newFlow(t, s, run, "checkout")

	if v1.Version != 1 {
		t.Fatalf("first version = %d", v1.Version)
	}
	for name, sql := range map[string]string{
		"script":      "UPDATE flow_versions SET script = 'evil()' WHERE id = '" + v1.ID.String() + "'",
		"steps":       "UPDATE flow_versions SET steps = '[]' WHERE id = '" + v1.ID.String() + "'",
		"version":     "UPDATE flow_versions SET version = 9 WHERE id = '" + v1.ID.String() + "'",
		"approval":    "UPDATE flow_versions SET approved_at = now() WHERE id = '" + v1.ID.String() + "'",
		"healed from": "UPDATE flow_versions SET healed_from_id = id WHERE id = '" + v1.ID.String() + "'",
		"source run":  "UPDATE flow_versions SET created_from_run_id = uuidv7() WHERE id = '" + v1.ID.String() + "'",
		"description": "UPDATE flow_versions SET description = 'x' WHERE id = '" + v1.ID.String() + "'",
	} {
		if err := testutil.TryExecSQL(t, url, sql); err == nil {
			t.Errorf("rewriting a version's %s succeeded", name)
		} else {
			wantViolation(t, err, checkViolation)
		}
	}

	_, err := newVersion(t, s, run, f, store.FlowVersionStatusHealed, nil)
	wantViolation(t, err, checkViolation)
	_, err = newVersion(t, s, run, other, store.FlowVersionStatusHealed, &v1.ID)
	wantViolation(t, err, foreignKeyViolation)
	v2, err := newVersion(t, s, run, f, store.FlowVersionStatusHealed, &v1.ID)
	if err != nil || v2.Version != 2 {
		t.Fatalf("healed version = %+v, %v", v2, err)
	}

	approver, err := s.CreateUser(t.Context(), store.CreateUserParams{Email: "approver@example.com", Name: "Approver"})
	if err != nil {
		t.Fatal(err)
	}
	if err := approve(t, s, v1, &approver.ID); err != nil {
		t.Fatal(err)
	}
	wantViolation(t, approve(t, s, v2, nil), uniqueViolation)         // one approved version per flow
	wantViolation(t, approve(t, s, v1, &approver.ID), checkViolation) // an approval is not rewritten
	// The approver may leave: their deletion only clears approved_by.
	testutil.ExecSQL(t, url, "DELETE FROM users WHERE id = '"+approver.ID.String()+"'")
	if n := testutil.QueryInt(t, url, "SELECT count(*) FROM flow_versions WHERE approved_by IS NULL AND approved_at IS NOT NULL"); n != 1 {
		t.Errorf("%d approved versions without an approver, want 1", n)
	}
	if err := s.RetireApprovedFlowVersion(t.Context(), store.RetireApprovedFlowVersionParams{OrgID: f.OrgID, FlowID: f.ID}); err != nil {
		t.Fatal(err)
	}
	wantViolation(t, approve(t, s, v1, nil), checkViolation) // retired is final
	if err := approve(t, s, v2, nil); err != nil {
		t.Fatal(err)
	}

	// The source run may go (retention); a repository's flows go with it.
	testutil.ExecSQL(t, url, "DELETE FROM runs WHERE id = '"+run.ID.String()+"'")
	testutil.ExecSQL(t, url, "DELETE FROM repos WHERE id = '"+run.RepoID.String()+"'")
	if n := testutil.QueryInt(t, url, "SELECT count(*) FROM flow_versions"); n != 0 {
		t.Errorf("%d versions outlived their repository", n)
	}
}

// TestStepScreenshotOfOwnRun: a step's screenshot must be its own run's artifact.
func TestStepScreenshotOfOwnRun(t *testing.T) {
	t.Parallel()
	s := testutil.NewStore(t)
	ctx := t.Context()
	fx := newFixture(t, s, "acme", 1)
	run, another := newRun(t, s, fx), newRun(t, s, fx)
	_, v := newFlow(t, s, run, "sign-up")
	fr, err := s.CreateFlowRun(ctx, store.CreateFlowRunParams{
		OrgID: run.OrgID, RunID: run.ID, FlowVersionID: v.ID, Mode: store.FlowRunModeReplay, Status: store.FlowRunStatusPassed,
	})
	if err != nil {
		t.Fatal(err)
	}
	step := func(runID, shot uuid.UUID) error {
		return s.CreateStep(ctx, store.CreateStepParams{
			OrgID: run.OrgID, RunID: runID, FlowRunID: fr.ID, Action: "goto", Code: `await page.goto("/");`,
			Status: store.StepStatusPassed, ScreenshotArtifactID: &shot,
		})
	}
	wantViolation(t, step(run.ID, newArtifact(t, s, another).ID), foreignKeyViolation)
	wantViolation(t, step(another.ID, newArtifact(t, s, another).ID), foreignKeyViolation) // not the flow run's run
	if err := step(run.ID, newArtifact(t, s, run).ID); err != nil {
		t.Fatal(err)
	}
}
