package api

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"

	"github.com/august-dev/august/backend/internal/github"
	"github.com/august-dev/august/backend/internal/githubapp"
	"github.com/august-dev/august/backend/internal/store"
)

// installErrorPath is where a failed connect lands when the org is unknown.
const installErrorPath = "/?error=github_install"

// StartGithubInstall redirects to GitHub's install page for the App.
func (s *Server) StartGithubInstall(ctx context.Context, _ StartGithubInstallRequestObject) (StartGithubInstallResponseObject, error) {
	a, userID, err := accessAndIdentity(ctx)
	if err != nil {
		return nil, err
	}
	location, value, err := s.GitHub.StartInstall(a, userID)
	if errors.Is(err, githubapp.ErrDisabled) {
		return nil, problem(http.StatusNotFound, err.Error())
	}
	if err != nil {
		return nil, err
	}
	return redirect{location: location, cookies: []*http.Cookie{githubapp.Cookie(value)}}, nil
}

// GithubSetup handles GitHub's redirect after an install: on to GitHub's
// authorize page to prove access, or back to the dashboard.
func (s *Server) GithubSetup(ctx context.Context, req GithubSetupRequestObject) (GithubSetupResponseObject, error) {
	id, err := identity(ctx)
	if err != nil {
		return nil, err
	}
	p := req.Params
	var installationID int64
	if p.InstallationId != nil {
		installationID = *p.InstallationId
	}
	res, err := s.GitHub.Setup(id.User.ID, deref(p.UnderscoreUnderscoreHostAugustGithub), deref(p.State), deref(p.SetupAction), installationID)
	switch {
	case errors.Is(err, githubapp.ErrDisabled):
		return nil, problem(http.StatusNotFound, err.Error())
	case errors.Is(err, githubapp.ErrInstall):
		s.Log.WarnContext(ctx, "github setup failed", slog.Any("error", err))
		return redirect{location: s.Auth.DashboardURL(installErrorPath), cookies: []*http.Cookie{githubapp.Cookie("")}}, nil
	case err != nil:
		return nil, err
	case res.AuthURL != "":
		return redirect{location: res.AuthURL, cookies: []*http.Cookie{githubapp.Cookie(res.Cookie)}}, nil
	}
	return redirect{location: s.Auth.DashboardURL(res.Path), cookies: []*http.Cookie{githubapp.Cookie("")}}, nil
}

// GithubInstallCallback completes connecting GitHub. It always redirects to
// the dashboard; failures are logged, and shown only as an error code.
func (s *Server) GithubInstallCallback(ctx context.Context, req GithubInstallCallbackRequestObject) (GithubInstallCallbackResponseObject, error) {
	id, err := identity(ctx)
	if err != nil {
		return nil, err
	}
	p := req.Params
	slug, err := s.GitHub.FinishInstall(ctx, id.User.ID, deref(p.UnderscoreUnderscoreHostAugustGithub), deref(p.State), deref(p.Code))
	clear := []*http.Cookie{githubapp.Cookie("")}
	settings := githubapp.SettingsPath(slug)
	switch {
	case errors.Is(err, githubapp.ErrDisabled):
		return nil, problem(http.StatusNotFound, err.Error())
	case errors.Is(err, githubapp.ErrClaimed):
		return redirect{location: s.Auth.DashboardURL(settings + "?error=github_claimed"), cookies: clear}, nil
	case errors.Is(err, githubapp.ErrInstall):
		s.Log.WarnContext(ctx, "github install failed", slog.Any("error", err))
		location := installErrorPath
		if slug != "" {
			location = settings + "?error=github_install"
		}
		return redirect{location: s.Auth.DashboardURL(location), cookies: clear}, nil
	case err != nil:
		return nil, err
	}
	return redirect{location: s.Auth.DashboardURL(settings + "?github=connected"), cookies: clear}, nil
}

// VisitStartGithubInstallResponse writes the response.
func (r redirect) VisitStartGithubInstallResponse(w http.ResponseWriter) error { return r.write(w) }

// VisitGithubSetupResponse writes the response.
func (r redirect) VisitGithubSetupResponse(w http.ResponseWriter) error { return r.write(w) }

// VisitGithubInstallCallbackResponse writes the response.
func (r redirect) VisitGithubInstallCallbackResponse(w http.ResponseWriter) error { return r.write(w) }

// ListGithubInstallations lists the GitHub accounts connected to the org.
func (s *Server) ListGithubInstallations(ctx context.Context, _ ListGithubInstallationsRequestObject) (ListGithubInstallationsResponseObject, error) {
	a, err := access(ctx)
	if err != nil {
		return nil, err
	}
	rows, err := s.Store.ListInstallations(ctx, a.Org.ID)
	if err != nil {
		return nil, err
	}
	out := make(ListGithubInstallations200JSONResponse, len(rows))
	for i, r := range rows {
		out[i] = GitHubInstallation{Id: r.ID, AccountLogin: r.AccountLogin, Suspended: r.SuspendedAt != nil}
	}
	return out, nil
}

// ListRepos lists the org's connected repositories.
func (s *Server) ListRepos(ctx context.Context, _ ListReposRequestObject) (ListReposResponseObject, error) {
	a, err := access(ctx)
	if err != nil {
		return nil, err
	}
	rows, err := s.Store.ListRepos(ctx, a.Org.ID)
	if err != nil {
		return nil, err
	}
	out := make(ListRepos200JSONResponse, len(rows))
	for i, r := range rows {
		out[i] = toRepo(r)
	}
	return out, nil
}

// UpdateRepo turns runs on or off for a repository.
func (s *Server) UpdateRepo(ctx context.Context, req UpdateRepoRequestObject) (UpdateRepoResponseObject, error) {
	a, err := access(ctx)
	if err != nil {
		return nil, err
	}
	r, err := s.Store.SetRepoEnabled(ctx, store.SetRepoEnabledParams{OrgID: a.Org.ID, ID: req.RepoId, Enabled: req.Body.Enabled})
	if errors.Is(err, store.ErrNotFound) {
		return nil, problem(http.StatusNotFound, "no such repository")
	}
	if err != nil {
		return nil, err
	}
	return UpdateRepo200JSONResponse(toRepo(r)), nil
}

func toRepo(r store.Repo) Repo {
	return Repo{Id: r.ID, FullName: r.FullName, DefaultBranch: r.DefaultBranch, Enabled: r.Enabled}
}

// githubWebhook serves POST /v1/github/webhook outside the generated server,
// because the signature must be checked over the raw body.
func (s *Server) githubWebhook(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(r.Body)
	if err != nil {
		WriteProblem(w, r, http.StatusRequestEntityTooLarge, "payload too large")
		return
	}
	err = s.GitHub.HandleWebhook(r.Context(), r.Header.Get(github.EventHeader), r.Header.Get(github.DeliveryHeader), r.Header.Get(github.SignatureHeader), body)
	switch {
	case err == nil:
		w.WriteHeader(http.StatusAccepted)
	case errors.Is(err, githubapp.ErrDisabled):
		WriteProblem(w, r, http.StatusNotFound, err.Error())
	case errors.Is(err, githubapp.ErrBadSignature):
		WriteProblem(w, r, http.StatusUnauthorized, err.Error())
	case errors.Is(err, githubapp.ErrBadWebhook):
		s.Log.WarnContext(r.Context(), "malformed webhook", slog.Any("error", err))
		WriteProblem(w, r, http.StatusBadRequest, "malformed webhook")
	default:
		s.Log.ErrorContext(r.Context(), "webhook failed", slog.Any("error", err))
		WriteProblem(w, r, http.StatusInternalServerError, "")
	}
}
