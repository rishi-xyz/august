// Package githubapp connects orgs to the GitHub App
// (.docs/03-architecture/github-integration.md): the install flow, with proof
// that the user controls the installation; repository sync; and webhooks that
// turn pushes and pull requests into runs. The App only reads code; nothing
// here writes to a repository.
package githubapp

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/riverqueue/river"

	"github.com/august-dev/august/backend/internal/config"
	"github.com/august-dev/august/backend/internal/github"
	"github.com/august-dev/august/backend/internal/httpx"
	"github.com/august-dev/august/backend/internal/jobs"
	"github.com/august-dev/august/backend/internal/rbac"
	"github.com/august-dev/august/backend/internal/store"
)

// StateCookie carries the install flow's state between redirects.
const StateCookie = "__Host-august_github"

// stateTTL bounds how long a user may take to install and authorize the App.
const stateTTL = 30 * time.Minute

// Errors returned to the API layer.
var (
	// ErrDisabled means no GitHub App is configured.
	ErrDisabled = errors.New("the GitHub App is not configured")
	// ErrInstall covers every failed install callback: bad state, denied
	// consent, or a user who cannot access the installation or the org.
	ErrInstall = errors.New("connecting GitHub failed")
	// ErrClaimed means another org already connected the installation.
	ErrClaimed = errors.New("this GitHub installation is connected to another org")
)

// Options configures New.
type Options struct {
	Store *store.Store
	Log   *slog.Logger
	// Jobs enqueues runs and repository syncs.
	Jobs jobs.Enqueuer
	// GitHub enables the service when it is non-nil and has an App.
	GitHub *config.GitHub
	// CallbackURL is the absolute URL of the install callback endpoint.
	CallbackURL string
	// DashboardURL is the dashboard origin, for links to runs from GitHub;
	// nil leaves the links out.
	DashboardURL *url.URL
	// HTTPClient calls GitHub; nil uses a client with a 10-second timeout.
	HTTPClient *http.Client
}

// Service implements the GitHub App integration.
type Service struct {
	store     *store.Store
	log       *slog.Logger
	jobs      jobs.Enqueuer
	app       *github.App // nil when disabled
	oauth     *github.OAuth
	api       *github.Client
	secret    []byte
	dashboard *url.URL
	web       *url.URL // GitHub's web URL; nil means github.com
}

// New returns a Service; without an App configured, every method but
// Enabled returns ErrDisabled.
func New(o Options) *Service {
	s := &Service{store: o.Store, log: o.Log, jobs: o.Jobs, dashboard: o.DashboardURL}
	if o.GitHub == nil || o.GitHub.App == nil {
		return s
	}
	gh, app := o.GitHub, o.GitHub.App
	s.web = gh.WebURL
	s.api = github.NewClient(gh.APIURL, o.HTTPClient)
	s.app = github.NewApp(app.ID, app.Slug, app.PrivateKey, gh.WebURL, s.api)
	s.oauth = github.NewOAuth(gh.ClientID, gh.ClientSecret, gh.WebURL, o.HTTPClient, o.CallbackURL)
	s.secret = app.WebhookSecret
	return s
}

// Enabled reports whether a GitHub App is configured.
func (s *Service) Enabled() bool { return s.app != nil }

// Cookie returns the state cookie for value ("" deletes it).
func Cookie(value string) *http.Cookie {
	if value == "" {
		return httpx.Cookie(StateCookie, "", -1)
	}
	return httpx.Cookie(StateCookie, value, stateTTL)
}

// installState rides in StateCookie through the flow.
type installState struct {
	Org          string    `json:"o"`
	User         uuid.UUID `json:"u"`
	Installation int64     `json:"i,omitempty"`
}

// StartInstall begins connecting GitHub to the org in a (the API guard has
// checked rbac.ManageRepos). It returns GitHub's install page and the state
// cookie value.
func (s *Service) StartInstall(a rbac.Access, userID uuid.UUID) (string, string, error) {
	if s.app == nil {
		return "", "", ErrDisabled
	}
	state, value, err := github.NewState(installState{Org: a.Org.Slug, User: userID})
	if err != nil {
		return "", "", err
	}
	return s.app.InstallURL(state), value, nil
}

// SetupResult says where the browser goes after GitHub's setup redirect:
// on to GitHub's authorize page (AuthURL, with Cookie set), or back to a
// dashboard path.
type SetupResult struct {
	AuthURL string
	Cookie  string
	Path    string
}

// Setup handles GitHub's redirect to the App's setup URL. GitHub's
// installation_id cannot be trusted on its own (anyone can type one), so a
// completed install continues through OAuth to prove the user can access it.
func (s *Service) Setup(userID uuid.UUID, cookieValue, state, action string, installationID int64) (SetupResult, error) {
	if s.app == nil {
		return SetupResult{}, ErrDisabled
	}
	var st installState
	if err := github.CheckState(cookieValue, state, &st); err != nil || st.User != userID {
		if action != "install" {
			// Repository changes made on github.com also land here, with no
			// flow of ours in progress; webhooks carry those changes.
			return SetupResult{Path: "/"}, nil
		}
		return SetupResult{}, fmt.Errorf("%w: %w", ErrInstall, github.ErrState)
	}
	if action == "request" {
		// An owner of the GitHub organization must approve the install first.
		return SetupResult{Path: SettingsPath(st.Org) + "?github=requested"}, nil
	}
	if installationID <= 0 {
		return SetupResult{}, fmt.Errorf("%w: no installation_id", ErrInstall)
	}
	st.Installation = installationID
	authURL, value, err := s.oauth.Start(st)
	if err != nil {
		return SetupResult{}, err
	}
	return SetupResult{AuthURL: authURL, Cookie: value}, nil
}

// FinishInstall completes the OAuth callback: it checks the state, proves
// the user can access the installation, re-checks their role in the org,
// links the installation to the org and syncs its repositories. It returns
// the org's slug, also with an error once the state has been read.
func (s *Service) FinishInstall(ctx context.Context, userID uuid.UUID, cookieValue, state, code string) (string, error) {
	if s.app == nil {
		return "", ErrDisabled
	}
	var st installState
	token, err := s.oauth.Finish(ctx, cookieValue, state, code, &st)
	if err != nil {
		return "", fmt.Errorf("%w: %w", ErrInstall, err)
	}
	if st.User != userID || st.Installation <= 0 {
		return "", fmt.Errorf("%w: state belongs to another flow", ErrInstall)
	}
	return st.Org, s.claim(ctx, userID, token, st)
}

// claim links st.Installation to st.Org once token's user is shown to
// control it and the caller may still manage the org's repositories.
func (s *Service) claim(ctx context.Context, userID uuid.UUID, token string, st installState) error {
	ids, err := s.api.UserInstallationIDs(ctx, token)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrInstall, err)
	}
	if !slices.Contains(ids, st.Installation) {
		return fmt.Errorf("%w: user cannot access installation %d", ErrInstall, st.Installation)
	}
	access, err := s.store.GetAccessBySlug(ctx, store.GetAccessBySlugParams{UserID: userID, Slug: st.Org})
	if errors.Is(err, store.ErrNotFound) || (err == nil && !rbac.Can(access.Role, rbac.ManageRepos)) {
		return fmt.Errorf("%w: no longer allowed to manage repos in %s", ErrInstall, st.Org)
	}
	if err != nil {
		return fmt.Errorf("load membership: %w", err)
	}
	inst, err := s.app.Installation(ctx, st.Installation)
	if err != nil {
		return fmt.Errorf("read installation: %w", err)
	}
	err = s.store.WithTx(ctx, func(q *store.Tx) error {
		row, err := q.ClaimInstallation(ctx, store.ClaimInstallationParams{
			OrgID: access.Org.ID, GithubInstallationID: inst.ID, AccountLogin: inst.Account.Login,
		})
		if errors.Is(err, store.ErrNotFound) {
			return ErrClaimed
		}
		if err != nil {
			return fmt.Errorf("claim installation: %w", err)
		}
		return s.syncRepos(ctx, q, row)
	})
	if err != nil {
		return err
	}
	s.log.InfoContext(ctx, "github installation connected", "org", st.Org, "installation", inst.ID, "account", inst.Account.Login)
	return nil
}

// SettingsPath is the dashboard page that manages an org's GitHub connection.
func SettingsPath(org string) string { return "/" + org + "/settings/github" }

// syncRepos makes the installation's repositories in the database match
// GitHub's list. It calls GitHub inside the caller's transaction: the install
// callback (the user waits for the result) and SyncWorker.
func (s *Service) syncRepos(ctx context.Context, q *store.Tx, inst store.GithubInstallation) error {
	gh, err := s.app.Install(ctx, inst.GithubInstallationID)
	if err != nil {
		return fmt.Errorf("act as installation: %w", err)
	}
	repos, err := gh.Repos(ctx)
	if err != nil {
		return fmt.Errorf("list installation repos: %w", err)
	}
	keep := make([]int64, 0, len(repos))
	for _, r := range repos {
		_, err := q.UpsertRepo(ctx, store.UpsertRepoParams{
			OrgID: inst.OrgID, InstallationID: inst.ID, GithubRepoID: r.ID, FullName: r.FullName, DefaultBranch: r.DefaultBranch,
		})
		if errors.Is(err, store.ErrNotFound) {
			s.log.WarnContext(ctx, "repository is connected to another org", "repo", r.FullName, "github_repo_id", r.ID)
			continue
		}
		if err != nil {
			return fmt.Errorf("upsert repo %s: %w", r.FullName, err)
		}
		keep = append(keep, r.ID)
	}
	return q.MarkReposRemoved(ctx, store.MarkReposRemovedParams{OrgID: inst.OrgID, InstallationID: inst.ID, Keep: keep})
}

// SyncWorker re-lists an installation's repositories (job github.sync).
type SyncWorker struct {
	river.WorkerDefaults[jobs.SyncInstallation]
	Service *Service
}

// Work runs one sync. An installation deleted meanwhile is skipped.
func (w *SyncWorker) Work(ctx context.Context, job *river.Job[jobs.SyncInstallation]) error {
	s := w.Service
	if s.app == nil {
		return river.JobCancel(ErrDisabled)
	}
	return s.store.WithTx(ctx, func(tx *store.Tx) error {
		inst, err := tx.GetInstallation(ctx, store.GetInstallationParams{OrgID: job.Args.OrgID, ID: job.Args.InstallationID})
		if errors.Is(err, store.ErrNotFound) || (err == nil && inst.DeletedAt != nil) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("load installation: %w", err)
		}
		err = s.syncRepos(ctx, tx, inst)
		if errors.Is(err, github.ErrNotFound) {
			// Uninstalled, and the webhook never came: GitHub no longer knows it.
			s.log.InfoContext(ctx, "github installation is gone; marking it deleted", "installation", inst.GithubInstallationID)
			return markDeleted(ctx, tx, inst)
		}
		return err
	})
}

// SyncAllWorker queues a resync of every active installation (job
// github.sync_all, periodic).
type SyncAllWorker struct {
	river.WorkerDefaults[jobs.SyncAllInstallations]
	Service *Service
}

// Work queues the syncs.
func (w *SyncAllWorker) Work(ctx context.Context, _ *river.Job[jobs.SyncAllInstallations]) error {
	s := w.Service
	if s.app == nil {
		return nil
	}
	return s.store.WithTx(ctx, func(tx *store.Tx) error {
		insts, err := tx.ListActiveInstallations(ctx)
		if err != nil {
			return fmt.Errorf("list installations: %w", err)
		}
		for _, inst := range insts {
			if err := s.jobs.Enqueue(ctx, tx, jobs.SyncInstallation{OrgID: inst.OrgID, InstallationID: inst.ID}); err != nil {
				return err
			}
		}
		return nil
	})
}

// syncAllEvery is how often every installation is resynced.
const syncAllEvery = 6 * time.Hour

// PeriodicJobs are the GitHub integration's scheduled jobs.
func PeriodicJobs() []*river.PeriodicJob {
	return []*river.PeriodicJob{
		river.NewPeriodicJob(river.PeriodicInterval(syncAllEvery), func() (river.JobArgs, *river.InsertOpts) {
			return jobs.SyncAllInstallations{}, nil
		}, nil),
	}
}
