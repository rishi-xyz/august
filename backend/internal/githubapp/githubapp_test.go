package githubapp_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/riverqueue/river/rivertest"

	"github.com/august-dev/august/backend/internal/githubapp"
	"github.com/august-dev/august/backend/internal/jobs"
	"github.com/august-dev/august/backend/internal/org"
	"github.com/august-dev/august/backend/internal/rbac"
	"github.com/august-dev/august/backend/internal/store"
	"github.com/august-dev/august/backend/internal/testutil"
)

const (
	ghUserID       = 77
	installationID = 9001
	sha1           = "1111111111111111111111111111111111111111"
	sha2           = "2222222222222222222222222222222222222222"
)

type env struct {
	svc    *githubapp.Service
	store  *store.Store
	gh     *testutil.FakeGitHub
	jobs   *jobs.Client
	user   uuid.UUID
	access rbac.Access
}

// newEnv makes an org "acme" owned by a user, and a fake GitHub App with one
// installation (two repositories) that the user can access.
func newEnv(t *testing.T) env {
	t.Helper()
	s := testutil.NewStore(t)
	gh := testutil.NewFakeGitHub(t, testutil.GitHubUser{ID: ghUserID, Login: "octo"})
	gh.EnableApp(t)
	gh.SetInstallation(testutil.FakeInstallation{ID: installationID, Account: "acme-gh", Users: []int64{ghUserID}, Repos: []testutil.FakeRepo{
		{ID: 1, FullName: "acme-gh/web", DefaultBranch: "main"},
		{ID: 2, FullName: "acme-gh/api", DefaultBranch: "trunk"},
	}})
	log, _ := testutil.NewLogger()
	u, err := s.CreateUser(t.Context(), store.CreateUserParams{Email: "owner@example.com"})
	if err != nil {
		t.Fatal(err)
	}
	o, err := org.New(s).Create(t.Context(), u.ID, "acme", "Acme")
	if err != nil {
		t.Fatal(err)
	}
	q, err := jobs.NewInserter(s, log)
	if err != nil {
		t.Fatal(err)
	}
	dashboard, _ := url.Parse("https://app.example.com")
	svc := githubapp.New(githubapp.Options{
		Store: s, Log: log, Jobs: q, GitHub: gh.Config(t), DashboardURL: dashboard,
		CallbackURL: dashboard.JoinPath("/api/v1/github/install/callback").String(),
	})
	return env{svc: svc, store: s, gh: gh, jobs: q, user: u.ID, access: rbac.Access{Org: o, Role: store.MemberRoleOwner}}
}

// install runs start → GitHub install page → setup → authorize → callback.
func (e env) install(t *testing.T, user uuid.UUID) error {
	t.Helper()
	installURL, cookie, err := e.svc.StartInstall(e.access, user)
	if err != nil {
		t.Fatal(err)
	}
	u, _ := url.Parse(installURL)
	if u.Path != "/apps/"+testutil.FakeAppSlug+"/installations/new" {
		t.Fatalf("install URL = %s", installURL)
	}
	res, err := e.svc.Setup(user, cookie, u.Query().Get("state"), "install", installationID)
	if err != nil {
		t.Fatal(err)
	}
	if res.AuthURL == "" {
		t.Fatalf("setup did not continue to GitHub: %+v", res)
	}
	cb := e.gh.Authorize(t, res.AuthURL)
	slug, err := e.svc.FinishInstall(t.Context(), user, res.Cookie, cb.Get("state"), cb.Get("code"))
	if err == nil && slug != "acme" {
		t.Fatalf("FinishInstall slug = %q", slug)
	}
	return err
}

func (e env) repos(t *testing.T) map[string]store.Repo {
	t.Helper()
	rows, err := e.store.ListRepos(t.Context(), e.access.Org.ID)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]store.Repo{}
	for _, r := range rows {
		out[r.FullName] = r
	}
	return out
}

func TestInstall(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	if err := e.install(t, e.user); err != nil {
		t.Fatal(err)
	}
	repos := e.repos(t)
	if len(repos) != 2 || repos["acme-gh/api"].DefaultBranch != "trunk" || !repos["acme-gh/web"].Enabled {
		t.Fatalf("repos = %+v", repos)
	}
	insts, _ := e.store.ListInstallations(t.Context(), e.access.Org.ID)
	if len(insts) != 1 || insts[0].AccountLogin != "acme-gh" {
		t.Fatalf("installations = %+v", insts)
	}
	// Connecting again is idempotent and picks up repository changes: a
	// rename keeps the row (and its history), a dropped repo leaves the list.
	webID := repos["acme-gh/web"].ID
	e.gh.SetInstallation(testutil.FakeInstallation{ID: installationID, Account: "acme-gh", Users: []int64{ghUserID}, Repos: []testutil.FakeRepo{
		{ID: 1, FullName: "acme-gh/web-renamed", DefaultBranch: "main"},
	}})
	if err := e.install(t, e.user); err != nil {
		t.Fatal(err)
	}
	if repos := e.repos(t); len(repos) != 1 || repos["acme-gh/web-renamed"].ID != webID {
		t.Fatalf("after resync repos = %+v", repos)
	}
}

func TestInstallRefused(t *testing.T) {
	t.Parallel()
	t.Run("user cannot access the installation", func(t *testing.T) {
		t.Parallel()
		e := newEnv(t)
		e.gh.SetInstallation(testutil.FakeInstallation{ID: installationID, Account: "victim", Users: []int64{1}})
		if err := e.install(t, e.user); !errors.Is(err, githubapp.ErrInstall) {
			t.Fatalf("err = %v, want ErrInstall", err)
		}
		if len(e.repos(t)) != 0 {
			t.Fatal("repositories were connected")
		}
	})
	t.Run("demoted during the flow", func(t *testing.T) {
		t.Parallel()
		e := newEnv(t)
		installURL, cookie, _ := e.svc.StartInstall(e.access, e.user)
		u, _ := url.Parse(installURL)
		res, err := e.svc.Setup(e.user, cookie, u.Query().Get("state"), "install", installationID)
		if err != nil {
			t.Fatal(err)
		}
		other, _ := e.store.CreateUser(t.Context(), store.CreateUserParams{Email: "o2@example.com"})
		_ = e.store.PutMembership(t.Context(), store.PutMembershipParams{OrgID: e.access.Org.ID, UserID: other.ID, Role: store.MemberRoleOwner})
		_ = e.store.PutMembership(t.Context(), store.PutMembershipParams{OrgID: e.access.Org.ID, UserID: e.user, Role: store.MemberRoleViewer})
		cb := e.gh.Authorize(t, res.AuthURL)
		if _, err := e.svc.FinishInstall(t.Context(), e.user, res.Cookie, cb.Get("state"), cb.Get("code")); !errors.Is(err, githubapp.ErrInstall) {
			t.Fatalf("err = %v, want ErrInstall", err)
		}
	})
	t.Run("claimed by another org", func(t *testing.T) {
		t.Parallel()
		e := newEnv(t)
		rival, _ := org.New(e.store).Create(t.Context(), e.user, "rival", "Rival")
		if _, err := e.store.ClaimInstallation(t.Context(), store.ClaimInstallationParams{OrgID: rival.ID, GithubInstallationID: installationID, AccountLogin: "x"}); err != nil {
			t.Fatal(err)
		}
		if err := e.install(t, e.user); !errors.Is(err, githubapp.ErrClaimed) {
			t.Fatalf("err = %v, want ErrClaimed", err)
		}
	})
	t.Run("state from another user or forged", func(t *testing.T) {
		t.Parallel()
		e := newEnv(t)
		installURL, cookie, _ := e.svc.StartInstall(e.access, e.user)
		state := mustQuery(t, installURL).Get("state")
		if _, err := e.svc.Setup(uuid.New(), cookie, state, "install", installationID); !errors.Is(err, githubapp.ErrInstall) {
			t.Errorf("other user: %v", err)
		}
		if _, err := e.svc.Setup(e.user, cookie, "forged", "install", installationID); !errors.Is(err, githubapp.ErrInstall) {
			t.Errorf("forged state: %v", err)
		}
		if _, err := e.svc.Setup(e.user, cookie, state, "install", 0); !errors.Is(err, githubapp.ErrInstall) {
			t.Errorf("no installation id: %v", err)
		}
		if _, err := e.svc.FinishInstall(t.Context(), e.user, cookie, state, "code"); !errors.Is(err, githubapp.ErrInstall) {
			t.Errorf("finish with the install-page cookie (no PKCE verifier): %v", err)
		}
	})
}

func TestSetupWithoutFlow(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	res, err := e.svc.Setup(e.user, "", "", "update", installationID)
	if err != nil || res.Path != "/" {
		t.Errorf("update from github.com = %+v, %v; want the dashboard", res, err)
	}
	installURL, cookie, _ := e.svc.StartInstall(e.access, e.user)
	res, err = e.svc.Setup(e.user, cookie, mustQuery(t, installURL).Get("state"), "request", 0)
	if err != nil || res.Path != "/acme/settings/github?github=requested" {
		t.Errorf("install request = %+v, %v", res, err)
	}
}

func TestDisabled(t *testing.T) {
	t.Parallel()
	svc := githubapp.New(githubapp.Options{})
	if svc.Enabled() {
		t.Fatal("Enabled() without an App")
	}
	if _, _, err := svc.StartInstall(rbac.Access{}, uuid.New()); !errors.Is(err, githubapp.ErrDisabled) {
		t.Errorf("StartInstall: %v", err)
	}
	if err := svc.HandleWebhook(t.Context(), "ping", "d", "", nil); !errors.Is(err, githubapp.ErrDisabled) {
		t.Errorf("HandleWebhook: %v", err)
	}
}

// send delivers a signed webhook.
func (e env) send(t *testing.T, event string, payload any) error {
	t.Helper()
	body, err := json.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	return e.svc.HandleWebhook(t.Context(), event, uuid.NewString(), testutil.SignWebhook(body), body)
}

// webRepo is the repository the webhook tests use.
const webRepo = "acme-gh/web"

// runs lists acme-gh/web's runs, newest first.
func (e env) runs(t *testing.T) []store.Run {
	t.Helper()
	repoID := e.repos(t)[webRepo].ID
	rows, err := e.store.ListRuns(t.Context(), store.ListRunsParams{OrgID: e.access.Org.ID, RepoID: &repoID, PageSize: 50})
	if err != nil {
		t.Fatal(err)
	}
	runs := make([]store.Run, len(rows))
	for i, r := range rows {
		runs[i] = r.Run
	}
	return runs
}

// push is a push event for a repository whose default branch is main.
func push(repoID int64, repo, ref, after string) map[string]any {
	return map[string]any{
		"ref": ref, "after": after, "installation": map[string]any{"id": installationID},
		"repository": map[string]any{"id": repoID, "full_name": repo, "default_branch": "main"},
	}
}

func pullRequest(action string, draft bool, headRepo int64) map[string]any {
	return map[string]any{
		"action": action, "number": 7, "installation": map[string]any{"id": installationID},
		"repository": map[string]any{"id": 1, "full_name": "acme-gh/web", "default_branch": "main"},
		"pull_request": map[string]any{
			"draft": draft,
			"head":  map[string]any{"ref": "feature", "sha": sha2, "repo": map[string]any{"id": headRepo}},
			"base":  map[string]any{"ref": "main", "sha": sha1, "repo": map[string]any{"id": 1}},
		},
	}
}

func TestWebhookRuns(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	if err := e.install(t, e.user); err != nil {
		t.Fatal(err)
	}
	events := []struct {
		event   string
		payload map[string]any
	}{
		{"push", push(1, "acme-gh/web", "refs/heads/main", sha1)},                                       // run
		{"push", push(1, "acme-gh/web", "refs/heads/feature", sha1)},                                    // not the default branch
		{"push", push(1, "acme-gh/web", "refs/tags/v1", sha1)},                                          // a tag
		{"push", push(1, "acme-gh/web", "refs/heads/main", "0000000000000000000000000000000000000000")}, // branch deleted
		{"push", push(999, "someone/else", "refs/heads/main", sha1)},                                    // not connected
		{"pull_request", pullRequest("opened", false, 1)},                                               // run
		{"pull_request", pullRequest("synchronize", false, 555)},                                        // run, from a fork
		{"pull_request", pullRequest("opened", true, 1)},                                                // draft
		{"pull_request", pullRequest("closed", false, 1)},                                               // not a code change
		{"ping", map[string]any{"zen": "Keep it logically awesome."}},                                   // ignored
		{"issues", map[string]any{"action": "opened"}},                                                  // not subscribed
	}
	for _, ev := range events {
		if err := e.send(t, ev.event, ev.payload); err != nil {
			t.Fatalf("%s: %v", ev.event, err)
		}
	}
	runs := e.runs(t)
	checkRuns(t, runs)
	if runs[1].Status != store.RunStatusCanceled || runs[0].Status != store.RunStatusQueued {
		t.Errorf("a newer PR run must cancel the older one: older %s, newer %s", runs[1].Status, runs[0].Status)
	}
	rivertest.RequireManyInserted(t.Context(), t, e.store.RiverDriver(), []rivertest.ExpectedJob{
		{Args: jobs.OrchestrateRun{}}, {Args: jobs.OrchestrateRun{}}, {Args: jobs.OrchestrateRun{}},
	})
}

// checkRuns checks the three runs TestWebhookRuns expects, newest first.
func checkRuns(t *testing.T, runs []store.Run) {
	t.Helper()
	if len(runs) != 3 {
		t.Fatalf("got %d runs, want 3: %+v", len(runs), runs)
	}
	fork, pr, base := runs[0], runs[1], runs[2]
	if base.Trigger != store.RunTriggerPush || base.Branch != "main" || base.HeadSha != sha1 || base.Mode != store.RunModeCloud {
		t.Errorf("baseline run = %+v", base)
	}
	if pr.Trigger != store.RunTriggerPullRequest || *pr.PrNumber != 7 || pr.HeadSha != sha2 || *pr.BaseSha != sha1 || pr.Branch != "feature" || pr.FromFork {
		t.Errorf("PR run = %+v", pr)
	}
	if !fork.FromFork {
		t.Errorf("fork run not marked from_fork: %+v", fork)
	}
}

func TestWebhookDelivery(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	if err := e.install(t, e.user); err != nil {
		t.Fatal(err)
	}
	body, _ := json.Marshal(push(1, "acme-gh/web", "refs/heads/main", sha1))
	sig := testutil.SignWebhook(body)

	tests := []struct {
		name                       string
		event, delivery, signature string
		body                       []byte
		want                       error
	}{
		{"unsigned", "push", "d1", "", body, githubapp.ErrBadSignature},
		{"wrong signature", "push", "d1", testutil.SignWebhook([]byte("other")), body, githubapp.ErrBadSignature},
		{"tampered body", "push", "d1", sig, append([]byte(" "), body...), githubapp.ErrBadSignature},
		{"no delivery id", "push", "", sig, body, githubapp.ErrBadWebhook},
		{"not json", "push", "d2", testutil.SignWebhook([]byte("{")), []byte("{"), githubapp.ErrBadWebhook},
		{"first delivery", "push", "d3", sig, body, nil},
		{"redelivery", "push", "d3", sig, body, nil},
	}
	for _, tt := range tests {
		if err := e.svc.HandleWebhook(t.Context(), tt.event, tt.delivery, tt.signature, tt.body); !errors.Is(err, tt.want) {
			t.Errorf("%s: err = %v, want %v", tt.name, err, tt.want)
		}
	}
	if n := len(e.runs(t)); n != 1 {
		t.Errorf("%d runs after a delivery and its redelivery, want 1", n)
	}
	// A delivery that failed is not recorded, so GitHub's redelivery works.
	if err := e.svc.HandleWebhook(t.Context(), "push", "d2", testutil.SignWebhook(body), body); err != nil {
		t.Errorf("redelivery of a failed delivery: %v", err)
	}
}

func TestWebhookLifecycle(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	if err := e.install(t, e.user); err != nil {
		t.Fatal(err)
	}
	inst := func(action string) map[string]any {
		return map[string]any{"action": action, "installation": map[string]any{"id": installationID, "account": map[string]any{"login": "acme-gh"}}}
	}
	baseline := func() error { return e.send(t, "push", push(1, "acme-gh/web", "refs/heads/main", sha1)) }
	count := func() int { return len(e.runs(t)) }

	steps := []struct {
		name    string
		do      func() error
		wantRun bool
	}{
		{"suspended", func() error { return e.send(t, "installation", inst("suspend")) }, false},
		{"unsuspended", func() error { return e.send(t, "installation", inst("unsuspend")) }, true},
		{"repo disabled", func() error {
			_, err := e.store.SetRepoEnabled(t.Context(), store.SetRepoEnabledParams{OrgID: e.access.Org.ID, ID: e.repos(t)["acme-gh/web"].ID, Enabled: false})
			return err
		}, false},
		{"repo enabled", func() error {
			_, err := e.store.SetRepoEnabled(t.Context(), store.SetRepoEnabledParams{OrgID: e.access.Org.ID, ID: e.repos(t)["acme-gh/web"].ID, Enabled: true})
			return err
		}, true},
	}
	for _, s := range steps {
		before := count()
		if err := s.do(); err != nil {
			t.Fatalf("%s: %v", s.name, err)
		}
		if err := baseline(); err != nil {
			t.Fatalf("%s: push: %v", s.name, err)
		}
		if got := count() > before; got != s.wantRun {
			t.Errorf("%s: push started a run = %v, want %v", s.name, got, s.wantRun)
		}
	}

	// Repositories added on github.com arrive by webhook; removed ones are kept as history.
	e.gh.SetInstallation(testutil.FakeInstallation{ID: installationID, Account: "acme-gh", Users: []int64{ghUserID}, Repos: []testutil.FakeRepo{
		{ID: 1, FullName: "acme-gh/web", DefaultBranch: "main"}, {ID: 3, FullName: "acme-gh/docs", DefaultBranch: "main"},
	}})
	if err := e.send(t, "installation_repositories", map[string]any{"action": "added", "installation": map[string]any{"id": installationID}}); err != nil {
		t.Fatal(err)
	}
	if _, ok := e.repos(t)["acme-gh/docs"]; ok {
		t.Fatal("the webhook synced inline; it should only enqueue a job")
	}
	sync := rivertest.RequireInserted(t.Context(), t, e.store.RiverDriver(), jobs.SyncInstallation{}, nil)
	worker := &githubapp.SyncWorker{Service: e.svc}
	if err := worker.Work(t.Context(), sync); err != nil {
		t.Fatal(err)
	}
	if repos := e.repos(t); len(repos) != 2 || repos["acme-gh/docs"].ID == uuid.Nil {
		t.Fatalf("after sync repos = %v", keys(repos))
	}

	if err := e.send(t, "installation", inst("deleted")); err != nil {
		t.Fatal(err)
	}
	if repos := e.repos(t); len(repos) != 0 {
		t.Errorf("after uninstall repos = %v", keys(repos))
	}
	if insts, _ := e.store.ListInstallations(t.Context(), e.access.Org.ID); len(insts) != 0 {
		t.Errorf("after uninstall installations = %+v", insts)
	}
}

// TestManyRepos checks that repository sync follows GitHub's pagination.
func TestManyRepos(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	var repos []testutil.FakeRepo
	for i := range 230 {
		repos = append(repos, testutil.FakeRepo{ID: int64(100 + i), FullName: fmt.Sprintf("acme-gh/r%03d", i), DefaultBranch: "main"})
	}
	e.gh.SetInstallation(testutil.FakeInstallation{ID: installationID, Account: "acme-gh", Users: []int64{ghUserID}, Repos: repos})
	if err := e.install(t, e.user); err != nil {
		t.Fatal(err)
	}
	if n := len(e.repos(t)); n != 230 {
		t.Errorf("synced %d repos, want 230", n)
	}
}

func mustQuery(t *testing.T, raw string) url.Values {
	t.Helper()
	u, err := url.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	return u.Query()
}

func keys(m map[string]store.Repo) string {
	var k []string
	for name := range m {
		k = append(k, name)
	}
	return strings.Join(k, ",")
}

// TestPeriodicSync: the periodic job resyncs every active installation and
// notices one uninstalled without a webhook.
func TestPeriodicSync(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	if err := e.install(t, e.user); err != nil {
		t.Fatal(err)
	}
	all := &githubapp.SyncAllWorker{Service: e.svc}
	sync := &githubapp.SyncWorker{Service: e.svc}
	if n := testutil.WorkJobs(t, e.store, all); n != 0 {
		t.Fatalf("%d sync_all jobs queued by the install, want 0", n)
	}
	if err := all.Work(t.Context(), nil); err != nil {
		t.Fatal(err)
	}
	e.gh.SetInstallation(testutil.FakeInstallation{ID: installationID, Account: "acme-gh", Users: []int64{ghUserID}, Repos: []testutil.FakeRepo{
		{ID: 1, FullName: "acme-gh/web", DefaultBranch: "main"}, {ID: 3, FullName: "acme-gh/docs", DefaultBranch: "main"},
	}})
	if n := testutil.WorkJobs(t, e.store, sync); n != 1 {
		t.Fatalf("%d installation syncs, want 1", n)
	}
	if repos := e.repos(t); len(repos) != 2 || repos["acme-gh/docs"].ID == uuid.Nil {
		t.Errorf("after resync repos = %v, want web and docs", keys(repos))
	}

	e.gh.RemoveInstallation(installationID)
	if err := all.Work(t.Context(), nil); err != nil {
		t.Fatal(err)
	}
	testutil.WorkJobs(t, e.store, sync)
	if insts, _ := e.store.ListInstallations(t.Context(), e.access.Org.ID); len(insts) != 0 {
		t.Errorf("an installation GitHub no longer knows is still active: %+v", insts)
	}
	if repos := e.repos(t); len(repos) != 0 {
		t.Errorf("repos of the gone installation = %v", keys(repos))
	}
	if err := all.Work(t.Context(), nil); err != nil {
		t.Fatal(err)
	}
	if n := testutil.WorkJobs(t, e.store, sync); n != 0 {
		t.Errorf("%d syncs queued for a deleted installation", n)
	}
}
