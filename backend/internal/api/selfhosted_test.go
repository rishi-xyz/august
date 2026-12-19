package api

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/august-dev/august/backend/internal/store"
	"github.com/august-dev/august/backend/internal/testutil"

	"github.com/august-dev/august/runner/client"
	"github.com/august-dev/august/runner/result"
	"github.com/august-dev/august/runner/upload"
)

// createToken creates an API token named name in org slug as u.
func (e runsEnv) createToken(t *testing.T, u user, slug, name string) CreatedAPIToken {
	t.Helper()
	rec := e.do(t, req{method: "POST", path: "/v1/orgs/" + slug + "/tokens", body: `{"name":"` + name + `"}`, session: u.session, csrf: u.csrf})
	var c CreatedAPIToken
	if rec.Code != http.StatusCreated || json.Unmarshal(rec.Body.Bytes(), &c) != nil {
		t.Fatalf("create token: %d %s", rec.Code, rec.Body)
	}
	if rec.Header().Get("Cache-Control") != "no-store" {
		t.Errorf("a secret must not be cached: %v", rec.Header())
	}
	return c
}

// listTokens lists acme's tokens as u.
func (e runsEnv) listTokens(t *testing.T, u user) []APIToken {
	t.Helper()
	rec := e.do(t, req{method: "GET", path: "/v1/orgs/acme/tokens", session: u.session})
	var ts []APIToken
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &ts) != nil {
		t.Fatalf("list tokens: %d %s", rec.Code, rec.Body)
	}
	return ts
}

// register registers a run with the bearer secret ("" for none).
func (e runsEnv) register(t *testing.T, secret, body string) *httptest.ResponseRecorder {
	t.Helper()
	h := map[string]string{}
	if secret != "" {
		h["Authorization"] = "Bearer " + secret
	}
	return e.do(t, req{method: "POST", path: "/v1/runner/runs", body: body, header: h})
}

// pushRun is a registration of a push to acme-gh/web's main.
const pushRun = `{"repo":"acme-gh/web","head_sha":"` + testutil.TestSHA + `","branch":"main","trigger":"push"}`

func TestAPITokens(t *testing.T) {
	t.Parallel()
	e := newRunsEnv(t)
	for name, tc := range map[string]struct {
		as   user
		r    req
		want int
	}{
		"viewer create": {e.viewer, req{method: "POST", path: "/v1/orgs/acme/tokens", body: `{"name":"ci"}`}, http.StatusForbidden},
		"blank name":    {e.owner, req{method: "POST", path: "/v1/orgs/acme/tokens", body: `{"name":"  "}`}, http.StatusBadRequest},
		"viewer list":   {e.viewer, req{method: "GET", path: "/v1/orgs/acme/tokens"}, http.StatusForbidden},
	} {
		if got := e.as(t, tc.as, tc.r); got != tc.want {
			t.Errorf("%s: %d, want %d", name, got, tc.want)
		}
	}

	c := e.createToken(t, e.owner, "acme", " GitHub Actions ")
	if !strings.HasPrefix(c.Secret, "aug_") || len(c.Secret) != len("aug_")+43 || c.Token.Prefix != c.Secret[:12] ||
		c.Token.Name != "GitHub Actions" || c.Token.Scope != APITokenScopeRunner || c.Token.CreatedBy == nil ||
		c.Token.CreatedBy.String() != e.owner.id || c.Token.LastUsedAt != nil {
		t.Fatalf("created %+v", c)
	}
	rec := e.do(t, req{method: "GET", path: "/v1/orgs/acme/tokens", session: e.owner.session})
	if strings.Contains(rec.Body.String(), c.Secret[12:]) {
		t.Fatal("the list shows the secret")
	}
	if ts := e.listTokens(t, e.owner); len(ts) != 1 || ts[0].Id != c.Token.Id || ts[0].Prefix != c.Token.Prefix {
		t.Fatalf("list = %+v", ts)
	}
}

func TestUseAndRevokeAPIToken(t *testing.T) {
	t.Parallel()
	e := newRunsEnv(t)
	c := e.createToken(t, e.owner, "acme", "ci")
	if rec := e.register(t, c.Secret, pushRun); rec.Code != http.StatusCreated {
		t.Fatalf("register: %d %s", rec.Code, rec.Body)
	}
	if ts := e.listTokens(t, e.owner); ts[0].LastUsedAt == nil || time.Since(*ts[0].LastUsedAt) > time.Minute {
		t.Errorf("last_used_at = %v", ts[0].LastUsedAt)
	}
	revoke := req{method: "DELETE", path: "/v1/orgs/acme/tokens/" + c.Token.Id.String()}
	if got := e.as(t, e.viewer, revoke); got != http.StatusForbidden {
		t.Errorf("viewer revoke: %d, want 403", got)
	}
	if got := e.as(t, e.owner, revoke); got != http.StatusNoContent {
		t.Fatalf("revoke: %d", got)
	}
	if got := e.as(t, e.owner, revoke); got != http.StatusNotFound {
		t.Errorf("revoke twice: %d, want 404", got)
	}
	wantProblem(t, e.register(t, c.Secret, pushRun), http.StatusUnauthorized)
	if ts := e.listTokens(t, e.owner); len(ts) != 0 {
		t.Errorf("a revoked token is listed: %+v", ts)
	}
}

// otherOrg creates org "other" with an outsider as owner and an API token.
func (e runsEnv) otherOrg(t *testing.T) (user, CreatedAPIToken) {
	t.Helper()
	outsider := e.newUser(t, "outsider@example.com")
	rec := e.do(t, req{method: "POST", path: "/v1/orgs", body: `{"slug":"other","name":"Other"}`, session: outsider.session, csrf: outsider.csrf})
	if rec.Code != http.StatusCreated {
		t.Fatal(rec.Code)
	}
	return outsider, e.createToken(t, outsider, "other", "ci")
}

func TestAPITokensAreOrgScoped(t *testing.T) {
	t.Parallel()
	e := newRunsEnv(t)
	mine := e.createToken(t, e.owner, "acme", "ci")
	outsider, theirs := e.otherOrg(t)

	// Another org's token cannot register runs of acme's repositories.
	wantProblem(t, e.register(t, theirs.Secret, pushRun), http.StatusNotFound)
	// Nor can either org see or revoke the other's tokens.
	if got := e.as(t, e.owner, req{method: "DELETE", path: "/v1/orgs/acme/tokens/" + theirs.Token.Id.String()}); got != http.StatusNotFound {
		t.Errorf("revoking another org's token: %d, want 404", got)
	}
	if got := e.as(t, outsider, req{method: "GET", path: "/v1/orgs/acme/tokens"}); got != http.StatusNotFound {
		t.Errorf("a non-member lists tokens: %d, want 404", got)
	}
	if rec := e.register(t, mine.Secret, pushRun); rec.Code != http.StatusCreated {
		t.Errorf("acme's own token: %d %s", rec.Code, rec.Body)
	}
}

func TestAPITokenCap(t *testing.T) {
	t.Parallel()
	e := newRunsEnv(t)
	for i := range 50 {
		e.createToken(t, e.owner, "acme", fmt.Sprint("ci-", i))
	}
	if got := e.as(t, e.owner, req{method: "POST", path: "/v1/orgs/acme/tokens", body: `{"name":"one more"}`}); got != http.StatusConflict {
		t.Errorf("token 51: %d, want 409", got)
	}
}

func TestRegisterRunnerRunRefuses(t *testing.T) {
	t.Parallel()
	e := newRunsEnv(t)
	c := e.createToken(t, e.owner, "acme", "ci")
	sha := testutil.TestSHA
	for name, tc := range map[string]struct {
		secret, body string
		want         int
	}{
		"no token":        {"", pushRun, http.StatusUnauthorized},
		"not an API key":  {"nope", pushRun, http.StatusUnauthorized},
		"unknown token":   {c.Secret[:len(c.Secret)-1] + "x", pushRun, http.StatusUnauthorized},
		"unknown repo":    {c.Secret, strings.Replace(pushRun, "acme-gh/web", "acme-gh/nope", 1), http.StatusNotFound},
		"pr without num":  {c.Secret, strings.Replace(pushRun, `"push"`, `"pull_request"`, 1), http.StatusUnprocessableEntity},
		"num without pr":  {c.Secret, strings.Replace(pushRun, `"push"`, `"push","pr_number":3`, 1), http.StatusUnprocessableEntity},
		"bad sha":         {c.Secret, strings.Replace(pushRun, sha, "HEAD", 1), http.StatusUnprocessableEntity},
		"no branch":       {c.Secret, strings.Replace(pushRun, `"main"`, `""`, 1), http.StatusUnprocessableEntity},
		"unknown trigger": {c.Secret, strings.Replace(pushRun, `"push"`, `"cron"`, 1), http.StatusUnprocessableEntity},
	} {
		rec := e.register(t, tc.secret, tc.body)
		if rec.Code != tc.want {
			t.Errorf("%s: %d %s, want %d", name, rec.Code, rec.Body, tc.want)
		}
	}
	// Turned-off repositories take no runs.
	if got := e.as(t, e.owner, req{method: "PATCH", path: "/v1/orgs/acme/repos/" + e.web.Id.String(), body: `{"enabled":false}`}); got != http.StatusOK {
		t.Fatal(got)
	}
	wantProblem(t, e.register(t, c.Secret, pushRun), http.StatusConflict)
}

func TestRegisterRunnerRun(t *testing.T) {
	t.Parallel()
	e := newRunsEnv(t)
	c := e.createToken(t, e.owner, "acme", "ci")
	pr := `{"repo":"acme-gh/web","head_sha":"` + testutil.TestSHA + `","base_sha":"` + strings.Repeat("b", 40) + `","branch":"feature","trigger":"pull_request","pr_number":7}`
	rec := e.register(t, c.Secret, pr)
	var reg RegisteredRun
	if rec.Code != http.StatusCreated || json.Unmarshal(rec.Body.Bytes(), &reg) != nil {
		t.Fatalf("register: %d %s", rec.Code, rec.Body)
	}
	r := reg.Run
	if rec.Header().Get("Cache-Control") != "no-store" || r.Mode != RunModeSelfhosted || r.Status != RunStatusBooting ||
		r.Trigger != RunTriggerPullRequest || r.PrNumber == nil || *r.PrNumber != 7 || r.RepoFullName != "acme-gh/web" ||
		r.StartedAt == nil || reg.RunToken == "" || time.Until(reg.ExpiresAt) < 5*time.Minute {
		t.Fatalf("registered %+v", reg)
	}
	// The dashboard lists the run.
	if got := e.as(t, e.viewer, req{method: "GET", path: "/v1/orgs/acme/runs/" + r.Id.String()}); got != http.StatusOK {
		t.Errorf("dashboard: %d", got)
	}
}

// selfHostedRun registers a push run with a new token and returns the
// runner env view of it: the stored run and its run token.
func (e runsEnv) selfHostedRun(t *testing.T) (store.Run, string) {
	t.Helper()
	c := e.createToken(t, e.owner, "acme", "ci")
	rec := e.register(t, c.Secret, pushRun)
	var reg RegisteredRun
	if rec.Code != http.StatusCreated || json.Unmarshal(rec.Body.Bytes(), &reg) != nil {
		t.Fatalf("register: %d %s", rec.Code, rec.Body)
	}
	run, err := e.db.GetRun(t.Context(), store.GetRunParams{OrgID: e.me(t, e.owner.session).Orgs[0].Id, ID: reg.Run.Id})
	if err != nil {
		t.Fatal(err)
	}
	return run, reg.RunToken
}

func TestSelfHostedRunUsesTheRunnerProtocol(t *testing.T) {
	t.Parallel()
	e := newRunnerEnv(t)
	run, tok := e.selfHostedRun(t)

	_, cfg := e.config(t, tok, run)
	if cfg.CloneToken != nil || len(cfg.Secrets) != 0 || cfg.Repo != "acme-gh/web" {
		t.Errorf("a self-hosted run gets no clone token or secrets: %+v", cfg)
	}
	// The run token opens this run only.
	if rec := e.call(t, tok, e.a, "GET", "/config", "", ""); rec.Code != http.StatusNotFound {
		t.Errorf("another run with this token: %d", rec.Code)
	}
	// August's LLM key is never spent on a self-hosted run.
	wantProblem(t, e.callWith(t, tok, run, "POST", "/llm/v1/messages", message("claude-sonnet-5-5", ""), map[string]string{PurposeHeader: "explore"}), http.StatusForbidden)

	a := e.upload(t, tok, run, "\x89PNG self-hosted")
	events := `{"events":[{"phase":"boot","status":"passed"}]}`
	if rec := e.call(t, tok, run, "POST", "/events", events, "k1"); rec.Code != http.StatusNoContent {
		t.Fatalf("events: %d %s", rec.Code, rec.Body)
	}
	finding := strings.Replace(bug, `"confidence"`, `"evidence":["`+a.Id.String()+`"],"confidence"`, 1)
	rec := e.call(t, tok, run, "POST", "/results", `{"findings":[`+finding+`]}`, "k2")
	var out RunnerOutcome
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &out) != nil || out.Status != RunStatusTriaging || out.Findings != 1 {
		t.Fatalf("results: %d %s", rec.Code, rec.Body)
	}
	// Triage concludes it as it does a cloud run, without the model.
	if e.status(t, run) != store.RunStatusTriaging {
		t.Errorf("run is %s", e.status(t, run))
	}
}

func TestRegisterRunnerRunRateLimit(t *testing.T) {
	t.Parallel()
	e := newRunsEnv(t)
	c := e.createToken(t, e.owner, "acme", "ci")
	for i := range 60 {
		if rec := e.register(t, c.Secret, pushRun); rec.Code != http.StatusCreated {
			t.Fatalf("registration %d: %d %s", i+1, rec.Code, rec.Body)
		}
	}
	rec := e.register(t, c.Secret, pushRun)
	wantProblem(t, rec, http.StatusTooManyRequests)
	if rec.Header().Get("Retry-After") == "" {
		t.Errorf("no Retry-After: %v", rec.Header())
	}
	// The limit is the token's: another token of the org still registers.
	if rec := e.register(t, e.createToken(t, e.owner, "acme", "other").Secret, pushRun); rec.Code != http.StatusCreated {
		t.Errorf("another token: %d %s", rec.Code, rec.Body)
	}
}

// runFiles writes a screenshot and a console log, as a run leaves them.
func runFiles(t *testing.T) (shot, logFile string) {
	t.Helper()
	dir := t.TempDir()
	var img bytes.Buffer
	if err := png.Encode(&img, image.NewGray(image.Rect(0, 0, 2, 2))); err != nil {
		t.Fatal(err)
	}
	shot, logFile = filepath.Join(dir, "step-1.png"), filepath.Join(dir, "console.log")
	for p, body := range map[string][]byte{shot: img.Bytes(), logFile: []byte("GET / 200\n")} {
		if err := os.WriteFile(p, body, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return shot, logFile
}

// TestSelfHostedUpload drives the runner's upload package against the real
// API and storage: register with an org API token, then send a run.
func TestSelfHostedUpload(t *testing.T) {
	t.Parallel()
	e := newRunnerEnv(t)
	srv := httptest.NewServer(e.h)
	t.Cleanup(srv.Close)
	o := upload.Options{BaseURL: srv.URL}
	reg := client.RegisterRun{Repo: "acme-gh/web", HeadSha: testutil.TestSHA, Branch: "main", Trigger: client.RunTriggerPush}

	_, _, err := upload.Register(t.Context(), o, "aug_wrong", reg)
	if ue, ok := errors.AsType[*upload.Error](err); !ok || ue.Status != http.StatusUnauthorized {
		t.Fatalf("a wrong token: %v", err)
	}

	shot, logFile := runFiles(t)
	run := result.Run{
		Phases: []client.RunnerEvent{{Phase: client.PhaseBoot, Status: client.PhaseStatusPassed}, {Phase: client.PhaseFlows, Status: client.PhaseStatusFailed}},
		Findings: []result.Finding{{NewFinding: client.NewFinding{
			Phase: client.PhaseFlows, Kind: client.FindingKindBug, Severity: client.SeverityHigh, Title: "Pay does nothing", Fingerprint: "fp-pay", Confidence: 0.9,
		}, EvidenceFiles: []string{shot}}},
		Flows: []result.Flow{{Name: "Checkout", Status: "failed", Steps: []result.FlowStep{{Index: 1, Status: "failed", Screenshot: shot}}}},
		Files: []result.File{{Kind: client.ArtifactKindLog, Path: logFile, ContentType: "text/plain"}},
	}
	c := e.createToken(t, e.owner, "acme", "ci")
	s, registered, err := upload.Register(t.Context(), o, c.Secret, reg)
	if err != nil || registered.Run.Mode != client.RunModeSelfhosted || s.Run != registered.Run.Id {
		t.Fatalf("register = %+v, %v", registered, err)
	}
	out, err := s.Send(t.Context(), run)
	if err != nil || out.Status != client.RunStatusTriaging || out.Findings != 1 {
		t.Fatalf("send = %+v, %v", out, err)
	}
	stored, err := e.db.GetRun(t.Context(), store.GetRunParams{OrgID: e.a.OrgID, ID: s.Run})
	if err != nil || stored.Status != store.RunStatusTriaging {
		t.Fatalf("run = %s, %v", stored.Status, err)
	}
	arts, err := e.db.ListRunArtifacts(t.Context(), store.ListRunArtifactsParams{OrgID: e.a.OrgID, RunID: s.Run})
	if err != nil || len(arts) != 2 {
		t.Fatalf("%d artifacts (the log and the screenshot, once), %v", len(arts), err)
	}
	// The run is over: its token opens nothing more.
	if _, err := s.Results(t.Context(), client.RunnerResults{}); err == nil {
		t.Error("results twice must be refused")
	}
}
