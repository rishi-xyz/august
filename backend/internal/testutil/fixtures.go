package testutil

import (
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/august-dev/august/backend/internal/jobs"
	"github.com/august-dev/august/backend/internal/orchestrator"
	"github.com/august-dev/august/backend/internal/store"
)

// TestSHA is a well-formed commit SHA for test runs.
const TestSHA = "0123456789abcdef0123456789abcdef01234567"

// Fixture is an org with one GitHub installation and one repository.
type Fixture struct {
	Org  store.Org
	Repo store.Repo
}

// NewFixture creates org slug with an installation and the repository
// slug/app, both with GitHub ID githubID (unique per database).
func NewFixture(t testing.TB, s *store.Store, slug string, githubID int64) Fixture {
	t.Helper()
	ctx := t.Context()
	org, err := s.CreateOrg(ctx, store.CreateOrgParams{Slug: slug, Name: strings.ToUpper(slug)})
	if err != nil {
		t.Fatal(err)
	}
	inst, err := s.CreateInstallation(ctx, store.CreateInstallationParams{
		OrgID: org.ID, GithubInstallationID: githubID, AccountLogin: slug,
	})
	if err != nil {
		t.Fatal(err)
	}
	repo, err := s.CreateRepo(ctx, store.CreateRepoParams{
		OrgID: org.ID, InstallationID: inst.ID, GithubRepoID: githubID, FullName: slug + "/app", DefaultBranch: "main",
	})
	if err != nil {
		t.Fatal(err)
	}
	return Fixture{Org: org, Repo: repo}
}

// PushRun returns the parameters of a push run on the fixture's repository.
func (f Fixture) PushRun() store.CreateRunParams {
	return store.CreateRunParams{
		OrgID: f.Org.ID, RepoID: f.Repo.ID, Trigger: store.RunTriggerPush, HeadSha: TestSHA, Branch: "main", Mode: store.RunModeCloud,
	}
}

// DryRun returns the parameters of a run that boots a proposed august.yml.
func DryRun(orgID, repoID uuid.UUID, augustYML string) store.CreateRunParams {
	return store.CreateRunParams{
		OrgID: orgID, RepoID: repoID, Trigger: store.RunTriggerManual, HeadSha: TestSHA, Branch: "main", Mode: store.RunModeCloud, DryRunConfig: &augustYML,
	}
}

// Move applies one orchestrator.Transition in its own transaction.
func Move(t testing.TB, s *store.Store, q jobs.Enqueuer, run store.Run, to store.RunStatus) (store.Run, error) {
	t.Helper()
	err := s.WithTx(t.Context(), func(tx *store.Tx) error {
		var err error
		run, err = orchestrator.Transition(t.Context(), tx, q, run, to)
		return err
	})
	return run, err
}

// BootRun creates the run p describes and moves it to booting.
func BootRun(t testing.TB, s *store.Store, q jobs.Enqueuer, p store.CreateRunParams) store.Run {
	t.Helper()
	run, err := s.CreateRun(t.Context(), p)
	if err != nil {
		t.Fatal(err)
	}
	if run, err = Move(t, s, q, run, store.RunStatusBooting); err != nil {
		t.Fatal(err)
	}
	return run
}

// Reload reads run as the database has it now.
func Reload(t testing.TB, s *store.Store, run store.Run) store.Run {
	t.Helper()
	r, err := s.GetRun(t.Context(), store.GetRunParams{OrgID: run.OrgID, ID: run.ID})
	if err != nil {
		t.Fatal(err)
	}
	return r
}
