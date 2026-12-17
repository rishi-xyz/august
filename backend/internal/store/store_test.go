package store_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/august-dev/august/backend/internal/store"
	"github.com/august-dev/august/backend/internal/testutil"
)

const sha = testutil.TestSHA

// fixture is one org with a GitHub installation and a repo.
// newFixture creates an org with an installation and a repository.
func newFixture(t *testing.T, s *store.Store, slug string, githubID int64) testutil.Fixture {
	t.Helper()
	return testutil.NewFixture(t, s, slug, githubID)
}

func newRun(t *testing.T, s *store.Store, f testutil.Fixture) store.Run {
	t.Helper()
	run, err := s.CreateRun(t.Context(), f.PushRun())
	if err != nil {
		t.Fatal(err)
	}
	return run
}

// wantViolation fails unless err is a Postgres error with SQLSTATE code.
func wantViolation(t *testing.T, err error, code string) {
	t.Helper()
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != code {
		t.Fatalf("error = %v, want SQLSTATE %s", err, code)
	}
}

const (
	uniqueViolation     = "23505"
	foreignKeyViolation = "23503"
	checkViolation      = "23514"
)

func TestMigrateIsIdempotent(t *testing.T) {
	t.Parallel()
	url := testutil.NewDatabase(t) // already migrated once
	log, logs := testutil.NewLogger()
	if err := store.Migrate(t.Context(), url, log); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(logs.String(), "migration applied") {
		t.Errorf("second migrate applied something:\n%s", logs.String())
	}
}

func TestOpenRejectsSchemaBehind(t *testing.T) {
	t.Parallel()
	url := testutil.NewDatabase(t)
	testutil.ExecSQL(t, url, "DELETE FROM goose_db_version WHERE version_id > 0") // as if never migrated

	if _, err := store.Open(t.Context(), url); !errors.Is(err, store.ErrSchemaBehind) {
		t.Fatalf("Open() = %v, want ErrSchemaBehind", err)
	}
}

func TestTenantIsolation(t *testing.T) {
	t.Parallel()
	s := testutil.NewStore(t)
	a := newFixture(t, s, "acme", 1)
	b := newFixture(t, s, "globex", 2)
	run := newRun(t, s, a)

	if _, err := s.GetRun(t.Context(), store.GetRunParams{OrgID: b.Org.ID, ID: run.ID}); !errors.Is(err, pgx.ErrNoRows) {
		t.Errorf("org B read org A's run: err = %v, want ErrNoRows", err)
	}
	if _, err := s.GetRepo(t.Context(), store.GetRepoParams{OrgID: b.Org.ID, ID: a.Repo.ID}); !errors.Is(err, pgx.ErrNoRows) {
		t.Errorf("org B read org A's repo: err = %v, want ErrNoRows", err)
	}
	_, err := s.CreateRun(t.Context(), store.CreateRunParams{
		OrgID: b.Org.ID, RepoID: a.Repo.ID, Trigger: store.RunTriggerPush, HeadSha: sha, Branch: "main", Mode: store.RunModeCloud,
	})
	wantViolation(t, err, foreignKeyViolation)
}

func TestRunConstraints(t *testing.T) {
	t.Parallel()
	s := testutil.NewStore(t)
	f := newFixture(t, s, "acme", 1)
	pr := int32(7)
	tests := []struct {
		name string
		p    store.CreateRunParams
	}{
		{name: "pull_request without number", p: store.CreateRunParams{Trigger: store.RunTriggerPullRequest, HeadSha: sha}},
		{name: "push with a PR number", p: store.CreateRunParams{Trigger: store.RunTriggerPush, PrNumber: &pr, HeadSha: sha}},
		{name: "short sha", p: store.CreateRunParams{Trigger: store.RunTriggerPush, HeadSha: "abc123"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := tt.p
			p.OrgID, p.RepoID, p.Branch, p.Mode = f.Org.ID, f.Repo.ID, "main", store.RunModeCloud
			_, err := s.CreateRun(t.Context(), p)
			wantViolation(t, err, checkViolation)
		})
	}
}

func TestTransitionRunStatus(t *testing.T) {
	t.Parallel()
	s := testutil.NewStore(t)
	f := newFixture(t, s, "acme", 1)
	run := newRun(t, s, f)
	if run.Status != store.RunStatusQueued || run.StartedAt != nil || !run.CostUsd.IsZero() {
		t.Fatalf("new run = %+v", run)
	}

	move := func(from, to store.RunStatus) (store.Run, error) {
		return s.TransitionRunStatus(t.Context(), store.TransitionRunStatusParams{
			OrgID: f.Org.ID, ID: run.ID, FromStatus: from, ToStatus: to,
		})
	}
	booted, err := move(store.RunStatusQueued, store.RunStatusBooting)
	if err != nil || booted.StartedAt == nil || booted.FinishedAt != nil {
		t.Fatalf("queued→booting = %+v, %v; want started_at set", booted, err)
	}
	if _, err := move(store.RunStatusQueued, store.RunStatusCanceled); !errors.Is(err, pgx.ErrNoRows) {
		t.Errorf("stale compare-and-set: err = %v, want ErrNoRows", err)
	}
	done, err := move(store.RunStatusBooting, store.RunStatusCanceled)
	if err != nil || done.FinishedAt == nil || done.FinishedAt.Before(*done.StartedAt) {
		t.Fatalf("booting→canceled = %+v, %v; want finished_at ≥ started_at", done, err)
	}
	queued := newRun(t, s, f)
	early, err := s.TransitionRunStatus(t.Context(), store.TransitionRunStatusParams{
		OrgID: f.Org.ID, ID: queued.ID, FromStatus: store.RunStatusQueued, ToStatus: store.RunStatusCanceled,
	})
	if err != nil || early.StartedAt != nil || early.FinishedAt == nil {
		t.Fatalf("queued→canceled = %+v, %v; want finished without a start", early, err)
	}
}

func TestListRunsPages(t *testing.T) {
	t.Parallel()
	s := testutil.NewStore(t)
	f := newFixture(t, s, "acme", 1)
	var ids []uuid.UUID
	for range 3 {
		ids = append(ids, newRun(t, s, f).ID)
	}

	page := func(before *uuid.UUID) []uuid.UUID {
		runs, err := s.ListRuns(t.Context(), store.ListRunsParams{
			OrgID: f.Org.ID, RepoID: &f.Repo.ID, BeforeID: before, PageSize: 2,
		})
		if err != nil {
			t.Fatal(err)
		}
		var got []uuid.UUID
		for _, r := range runs {
			if r.RepoFullName != f.Repo.FullName {
				t.Errorf("repo name = %q", r.RepoFullName)
			}
			got = append(got, r.Run.ID)
		}
		return got
	}
	first := page(nil)
	if len(first) != 2 || first[0] != ids[2] || first[1] != ids[1] {
		t.Fatalf("first page = %v, want newest two of %v", first, ids)
	}
	if second := page(&first[1]); len(second) != 1 || second[0] != ids[0] {
		t.Fatalf("second page = %v, want [%v]", second, ids[0])
	}
}

func TestWithTx(t *testing.T) {
	t.Parallel()
	s := testutil.NewStore(t)
	errBoom := errors.New("boom")

	err := s.WithTx(t.Context(), func(q *store.Tx) error {
		if _, err := q.CreateOrg(t.Context(), store.CreateOrgParams{Slug: "rolled-back", Name: "R"}); err != nil {
			return err
		}
		return errBoom
	})
	if !errors.Is(err, errBoom) {
		t.Fatalf("WithTx() = %v, want errBoom", err)
	}
	if _, err := s.GetOrgBySlug(t.Context(), "rolled-back"); !errors.Is(err, pgx.ErrNoRows) {
		t.Errorf("org survived rollback: err = %v", err)
	}

	err = s.WithTx(t.Context(), func(q *store.Tx) error {
		_, err := q.CreateOrg(t.Context(), store.CreateOrgParams{Slug: "committed", Name: "C"})
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.GetOrgBySlug(t.Context(), "committed"); err != nil {
		t.Errorf("committed org missing: %v", err)
	}
}

func TestMemberships(t *testing.T) {
	t.Parallel()
	s := testutil.NewStore(t)
	ctx := t.Context()
	a := newFixture(t, s, "acme", 1)
	b := newFixture(t, s, "globex", 2)
	u, err := s.CreateUser(ctx, store.CreateUserParams{Email: "Dev@Example.com", Name: "Dev"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateUser(ctx, store.CreateUserParams{Email: "dev@example.COM", Name: "Dup"}); err == nil {
		t.Error("emails must be unique case-insensitively")
	}

	put := func(org uuid.UUID, role store.MemberRole) {
		t.Helper()
		if err := s.PutMembership(ctx, store.PutMembershipParams{OrgID: org, UserID: u.ID, Role: role}); err != nil {
			t.Fatal(err)
		}
	}
	put(a.Org.ID, store.MemberRoleViewer)
	put(a.Org.ID, store.MemberRoleAdmin) // role change, not a second row
	put(b.Org.ID, store.MemberRoleMember)

	role, err := s.GetMembershipRole(ctx, store.GetMembershipRoleParams{OrgID: a.Org.ID, UserID: u.ID})
	if err != nil || role != store.MemberRoleAdmin {
		t.Errorf("role = %v, %v; want admin", role, err)
	}
	orgs, err := s.ListUserOrgs(ctx, u.ID)
	if err != nil || len(orgs) != 2 || orgs[0].Slug != "acme" || orgs[1].Role != store.MemberRoleMember {
		t.Errorf("ListUserOrgs = %+v, %v", orgs, err)
	}
}

func TestFindings(t *testing.T) {
	t.Parallel()
	s := testutil.NewStore(t)
	ctx := t.Context()
	f := newFixture(t, s, "acme", 1)
	other := newFixture(t, s, "globex", 2)
	first, second := newRun(t, s, f), newRun(t, s, f)

	create := func(run store.Run, repo uuid.UUID, sev store.Severity, fp string) (store.Finding, error) {
		return s.CreateFinding(ctx, store.CreateFindingParams{
			OrgID: f.Org.ID, RepoID: repo, RunID: run.ID, Phase: store.PhaseFlows, Kind: store.FindingKindBug,
			Severity: sev, Title: "Checkout button does nothing", Fingerprint: fp, Location: []byte(`{}`),
			ReproSteps: []string{"open /cart", "click Checkout"}, Confidence: 0.9, IsNew: true,
		})
	}
	if _, err := create(first, f.Repo.ID, store.SeverityLow, "fp-1"); err != nil {
		t.Fatal(err)
	}
	if _, err := create(second, f.Repo.ID, store.SeverityLow, "fp-2"); err != nil {
		t.Fatal(err)
	}
	crit, err := create(second, f.Repo.ID, store.SeverityCritical, "fp-1")
	if err != nil {
		t.Fatal(err)
	}
	_, err = create(second, other.Repo.ID, store.SeverityLow, "fp-x")
	wantViolation(t, err, foreignKeyViolation) // repo_id must match the run's repo

	list, err := s.ListFindingsByRun(ctx, store.ListFindingsByRunParams{OrgID: f.Org.ID, RunID: second.ID})
	if err != nil || len(list) != 2 || list[0].ID != crit.ID {
		t.Fatalf("ListFindingsByRun = %+v, %v; want critical first", list, err)
	}
	_, err = create(second, f.Repo.ID, store.SeverityHigh, "fp-2")
	wantViolation(t, err, uniqueViolation) // one finding per fingerprint per run

	art := newArtifact(t, s, second)
	evidence := store.AddFindingEvidenceParams{OrgID: f.Org.ID, FindingID: crit.ID, ArtifactID: art.ID}
	for range 2 { // idempotent
		if err := s.AddFindingEvidence(ctx, evidence); err != nil {
			t.Fatal(err)
		}
	}
}

func TestSuppressions(t *testing.T) {
	t.Parallel()
	s := testutil.NewStore(t)
	fp, glob := "fp-1", "web/**"
	f, other := newFixture(t, s, "acme", 1), newFixture(t, s, "globex", 2)
	add := func(org uuid.UUID, repo *uuid.UUID, scope store.SuppressionScope, fingerprint, path *string) (store.Suppression, error) {
		return s.CreateSuppression(t.Context(), store.CreateSuppressionParams{
			OrgID: org, RepoID: repo, Scope: scope, Fingerprint: fingerprint, PathGlob: path, Reason: "known",
		})
	}
	orgWide, err := add(f.Org.ID, nil, store.SuppressionScopeFingerprint, &fp, nil)
	if err != nil {
		t.Fatal(err)
	}
	repo, err := add(f.Org.ID, &f.Repo.ID, store.SuppressionScopePath, nil, &glob)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := add(other.Org.ID, &other.Repo.ID, store.SuppressionScopeFingerprint, &fp, nil); err != nil {
		t.Fatal(err)
	}
	sibling, err := s.CreateRepo(t.Context(), store.CreateRepoParams{
		OrgID: f.Org.ID, InstallationID: f.Repo.InstallationID, GithubRepoID: 3, FullName: "acme/api", DefaultBranch: "main",
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := add(f.Org.ID, &sibling.ID, store.SuppressionScopePath, nil, &glob); err != nil { // not acme/app's
		t.Fatal(err)
	}
	_, err = add(f.Org.ID, nil, store.SuppressionScopeFingerprint, nil, &glob)
	wantViolation(t, err, checkViolation) // the scope's own field must be set, and only it
	_, err = add(f.Org.ID, &other.Repo.ID, store.SuppressionScopeFingerprint, &fp, nil)
	wantViolation(t, err, foreignKeyViolation) // another org's repo

	got, err := s.ListSuppressions(t.Context(), store.ListSuppressionsParams{OrgID: f.Org.ID, RepoID: f.Repo.ID})
	if err != nil || len(got) != 2 || got[0].ID != orgWide.ID || got[1].ID != repo.ID {
		t.Errorf("ListSuppressions = %+v, %v; want the org-wide one and the repo's", got, err)
	}
}

// newArtifact records a pending screenshot for run.
func newArtifact(t *testing.T, s *store.Store, run store.Run) store.Artifact {
	t.Helper()
	art, err := s.CreateArtifact(t.Context(), store.CreateArtifactParams{
		ID: uuid.New(), OrgID: run.OrgID, RunID: run.ID, Kind: store.ArtifactKindScreenshot, S3Key: "acme/run/" + uuid.NewString(),
		Name: "1.png", ContentType: "image/png", Bytes: 10, Sha256: make([]byte, 32),
	})
	if err != nil {
		t.Fatal(err)
	}
	return art
}

func TestArtifactsListedOnceUploaded(t *testing.T) {
	t.Parallel()
	s := testutil.NewStore(t)
	ctx := t.Context()
	f := newFixture(t, s, "acme", 1)
	run := newRun(t, s, f)
	art := newArtifact(t, s, run)
	byRun := store.ListRunArtifactsParams{OrgID: f.Org.ID, RunID: run.ID}
	if arts, err := s.ListRunArtifacts(ctx, byRun); err != nil || len(arts) != 0 {
		t.Errorf("before upload ListRunArtifacts = %+v, %v; want none", arts, err)
	}
	if _, err := s.MarkArtifactUploaded(ctx, store.MarkArtifactUploadedParams{OrgID: f.Org.ID, ID: art.ID}); err != nil {
		t.Fatal(err)
	}
	if arts, err := s.ListRunArtifacts(ctx, byRun); err != nil || len(arts) != 1 {
		t.Errorf("after upload ListRunArtifacts = %+v, %v", arts, err)
	}
}
