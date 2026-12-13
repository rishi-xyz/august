package testutil

import (
	"strings"
	"testing"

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
