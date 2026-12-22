package api

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
	"time"

	"github.com/august-dev/august/backend/internal/store"
	"github.com/august-dev/august/backend/internal/testutil"
	"github.com/august-dev/august/backend/internal/token"

	"github.com/august-dev/august/runner/llm"
)

// runnerEnv has two booting runs of acme-gh/web, each with a run token.
type runnerEnv struct {
	runsEnv
	a, b       store.Run
	tokA, tokB string
}

func newRunnerEnv(t *testing.T, opts ...func(*Options)) runnerEnv {
	t.Helper()
	s3 := testutil.NewS3(t)
	e := runnerEnv{runsEnv: newRunsEnv(t, append([]func(*Options){func(o *Options) { o.S3 = s3 }}, opts...)...)}
	q := testutil.NewInserter(t, e.db)
	org := e.me(t, e.owner.session).Orgs[0].Id
	boot := func() (store.Run, string) {
		_, r := e.start(t, e.owner, e.web, `{}`)
		run, err := e.db.GetRun(t.Context(), store.GetRunParams{OrgID: org, ID: r.Id})
		if err != nil {
			t.Fatal(err)
		}
		if run, err = testutil.Move(t, e.db, q, run, store.RunStatusBooting); err != nil {
			t.Fatal(err)
		}
		return run, e.mint(t, run, time.Hour)
	}
	e.a, e.tokA = boot()
	e.b, e.tokB = boot()
	return e
}

// bootRun creates the run p describes, moves it to booting and mints its token.
func (e runnerEnv) bootRun(t *testing.T, p store.CreateRunParams) (store.Run, string) {
	t.Helper()
	run := testutil.BootRun(t, e.db, testutil.NewInserter(t, e.db), p)
	return run, e.mint(t, run, time.Hour)
}

// mint gives run a new token, as the orchestrator does before launching.
func (e runnerEnv) mint(t *testing.T, run store.Run, ttl time.Duration) string {
	t.Helper()
	tok, hash := token.New()
	if err := e.db.ReplaceRunToken(t.Context(), store.ReplaceRunTokenParams{
		TokenHash: hash, OrgID: run.OrgID, RunID: run.ID, ExpiresAt: time.Now().Add(ttl),
	}); err != nil {
		t.Fatal(err)
	}
	return tok
}

// call sends a runner request for run with tok; key is the Idempotency-Key ("" for none).
func (e runnerEnv) call(t *testing.T, tok string, run store.Run, method, path, body, key string) *httptest.ResponseRecorder {
	t.Helper()
	return e.callWith(t, tok, run, method, path, body, map[string]string{"Idempotency-Key": key})
}

// callWith sends a runner request for run with tok and the non-empty headers h.
func (e runnerEnv) callWith(t *testing.T, tok string, run store.Run, method, path, body string, h map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	for k, v := range h {
		if v == "" {
			delete(h, k)
		}
	}
	if tok != "" {
		h["Authorization"] = "Bearer " + tok
	}
	return e.do(t, req{method: method, path: "/v1/runner/runs/" + run.ID.String() + path, body: body, header: h})
}

// status is run's status in the database.
func (e runnerEnv) status(t *testing.T, run store.Run) store.RunStatus {
	t.Helper()
	return testutil.Reload(t, e.db, run).Status
}

func TestRunnerAuth(t *testing.T) {
	t.Parallel()
	e := newRunnerEnv(t)
	for name, tc := range map[string]struct {
		tok  string
		run  store.Run
		want int
	}{
		"no token":            {"", e.a, http.StatusUnauthorized},
		"unknown token":       {"nope", e.a, http.StatusUnauthorized},
		"another run's token": {e.tokB, e.a, http.StatusNotFound},
		"session-less read":   {e.tokA, e.a, http.StatusOK},
	} {
		if rec := e.call(t, tc.tok, tc.run, "GET", "/config", "", ""); rec.Code != tc.want {
			t.Errorf("%s: %d %s, want %d", name, rec.Code, rec.Body, tc.want)
		}
	}
	// A session does not open the runner protocol.
	rec := e.do(t, req{method: "GET", path: "/v1/runner/runs/" + e.a.ID.String() + "/config", session: e.owner.session})
	wantProblem(t, rec, http.StatusUnauthorized)

	expired := e.mint(t, e.b, -time.Minute)
	if rec := e.call(t, expired, e.b, "GET", "/config", "", ""); rec.Code != http.StatusUnauthorized {
		t.Errorf("expired token: %d", rec.Code)
	}
	if rec := e.call(t, e.tokB, e.b, "GET", "/config", "", ""); rec.Code != http.StatusUnauthorized {
		t.Errorf("a replaced token must stop working: %d", rec.Code)
	}
	if _, err := testutil.Move(t, e.db, testutil.NewInserter(t, e.db), e.a, store.RunStatusCanceled); err != nil {
		t.Fatal(err)
	}
	if rec := e.call(t, e.tokA, e.a, "GET", "/config", "", ""); rec.Code != http.StatusConflict {
		t.Errorf("a canceled run's token: %d", rec.Code)
	}
}

// config fetches run's config with tok.
func (e runnerEnv) config(t *testing.T, tok string, run store.Run) (*httptest.ResponseRecorder, RunnerConfig) {
	t.Helper()
	rec := e.call(t, tok, run, "GET", "/config", "", "")
	var cfg RunnerConfig
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &cfg) != nil {
		t.Fatalf("config: %d %s", rec.Code, rec.Body)
	}
	return rec, cfg
}

func TestRunnerConfig(t *testing.T) {
	t.Parallel()
	e := newRunnerEnv(t)
	rec, cfg := e.config(t, e.tokA, e.a)
	if rec.Header().Get("Cache-Control") != "no-store" || cfg.Run.Id != e.a.ID || cfg.Repo != "acme-gh/web" ||
		cfg.CloneUrl != e.gh.URL+"/acme-gh/web.git" || len(cfg.Secrets) != 0 || cfg.CloneToken == nil ||
		cfg.LlmModels.Judge != llm.PurposeModels["judge"] || cfg.LlmModels.Triage != llm.PurposeModels["triage"] {
		t.Fatalf("config = %+v (%v)", cfg, rec.Header())
	}
	src, err := e.db.GetCloneSource(t.Context(), store.GetCloneSourceParams{OrgID: e.a.OrgID, RunID: e.a.ID})
	if err != nil {
		t.Fatal(err)
	}
	want := testutil.FakeTokenScope{RepositoryIDs: []int64{src.GithubRepoID}, Permissions: map[string]string{"contents": "read"}}
	if got := e.gh.TokenScope(*cfg.CloneToken); !reflect.DeepEqual(got, want) {
		t.Errorf("clone token scope = %+v, want %+v", got, want)
	}
}

// TestRunnerConfigDryRun: a dry run's config carries the august.yml to boot.
func TestRunnerConfigDryRun(t *testing.T) {
	t.Parallel()
	e := newRunnerEnv(t)
	const yml = "version: 1\n"
	run, tok := e.bootRun(t, testutil.DryRun(e.a.OrgID, e.a.RepoID, yml))
	if _, cfg := e.config(t, tok, run); !cfg.Run.DryRun || cfg.DryRunConfig == nil || *cfg.DryRunConfig != yml {
		t.Errorf("dry run config = %+v", cfg)
	}
	if _, cfg := e.config(t, e.tokA, e.a); cfg.Run.DryRun || cfg.DryRunConfig != nil {
		t.Errorf("another run's config = %+v", cfg)
	}
}

// upload prepares, PUTs and completes one artifact of run.
func (e runnerEnv) upload(t *testing.T, tok string, run store.Run, body string) Artifact {
	t.Helper()
	sum := sha256.Sum256([]byte(body))
	spec := fmt.Sprintf(`{"artifacts":[{"kind":"screenshot","name":"home.png","content_type":"image/png","bytes":%d,"sha256":"%s"}]}`, len(body), hex.EncodeToString(sum[:]))
	rec := e.call(t, tok, run, "POST", "/artifacts", spec, "")
	var out PreparedArtifacts
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &out) != nil || len(out.Uploads) != 1 {
		t.Fatalf("prepare: %d %s", rec.Code, rec.Body)
	}
	up := out.Uploads[0]
	h := http.Header{}
	for k, v := range up.Headers {
		h.Set(k, v)
	}
	complete := "/artifacts/" + up.Artifact.Id.String() + "/complete"
	if rec := e.call(t, tok, run, "POST", complete, "", ""); rec.Code != http.StatusConflict {
		t.Errorf("complete before the upload: %d", rec.Code)
	}
	if code := testutil.PutPresigned(t, up.Url, h, body); code != http.StatusOK {
		t.Fatalf("PUT: %d", code)
	}
	rec = e.call(t, tok, run, "POST", complete, "", "")
	var a Artifact
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &a) != nil || a.Id != up.Artifact.Id {
		t.Fatalf("complete: %d %s", rec.Code, rec.Body)
	}
	return a
}

func TestRunnerArtifacts(t *testing.T) {
	t.Parallel()
	e := newRunnerEnv(t)
	a := e.upload(t, e.tokA, e.a, "\x89PNG a")
	if rec := e.call(t, e.tokB, e.b, "POST", "/artifacts/"+a.Id.String()+"/complete", "", ""); rec.Code != http.StatusNotFound {
		t.Errorf("completing another run's artifact: %d", rec.Code)
	}
	if rec := e.call(t, e.tokA, e.a, "POST", "/artifacts", `{"artifacts":[{"kind":"screenshot","name":"x.png","content_type":"image/png","bytes":1,"sha256":"zz"}]}`, ""); rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("bad sha256: %d", rec.Code)
	}
	if rec := e.call(t, e.tokA, e.a, "POST", "/artifacts", `{"artifacts":[{"kind":"screenshot","name":"x.exe","content_type":"application/x-msdownload","bytes":1,"sha256":"`+hex.EncodeToString(make([]byte, 32))+`"}]}`, ""); rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("disallowed type: %d", rec.Code)
	}
}

// bug is a high-severity finding as the runner reports it.
const bug = `{"phase":"flows","kind":"bug","severity":"high","title":"Checkout fails","fingerprint":"fp-checkout","confidence":0.9}`

func TestRunnerEvents(t *testing.T) {
	t.Parallel()
	e := newRunnerEnv(t)
	if rec := e.call(t, e.tokA, e.a, "POST", "/results", `{"findings":[`+bug+`]}`, ""); rec.Code != http.StatusConflict {
		t.Errorf("results while booting without a blocker: %d", rec.Code)
	}
	e.passBoot(t)
	if rec := e.call(t, e.tokA, e.a, "POST", "/events", `{"events":[{"phase":"warp","status":"passed"}]}`, ""); rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("unknown phase: %d", rec.Code)
	}

	blocker := `{"phase":"boot","kind":"blocker","severity":"critical","title":"App did not start","fingerprint":"fp-boot","confidence":1}`
	rec := e.call(t, e.tokB, e.b, "POST", "/results", `{"findings":[`+blocker+`],"fail_on":"critical"}`, "")
	if rec.Code != http.StatusOK || e.status(t, e.b) != store.RunStatusBlocked {
		t.Errorf("a blocker while booting: %d %s, run %s", rec.Code, rec.Body, e.status(t, e.b))
	}
}

// passBoot reports run a's boot phase passed, which moves it to testing.
func (e runnerEnv) passBoot(t *testing.T) {
	t.Helper()
	events := `{"events":[{"phase":"boot","status":"running"},{"phase":"boot","status":"passed","summary":{"seconds":12}}]}`
	if rec := e.call(t, e.tokA, e.a, "POST", "/events", events, "ev-1"); rec.Code != http.StatusNoContent || e.status(t, e.a) != store.RunStatusTesting {
		t.Fatalf("boot passed: %d %s, run %s", rec.Code, rec.Body, e.status(t, e.a))
	}
}

func TestRunnerResults(t *testing.T) {
	t.Parallel()
	e := newRunnerEnv(t)
	e.passBoot(t)
	other := e.upload(t, e.tokB, e.b, "\x89PNG b")
	stolen := `{"phase":"flows","kind":"bug","severity":"low","title":"x","fingerprint":"fp-x","confidence":1,"evidence":["` + other.Id.String() + `"]}`
	if rec := e.call(t, e.tokA, e.a, "POST", "/results", `{"findings":[`+bug+`,`+stolen+`]}`, ""); rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("another run's evidence: %d %s", rec.Code, rec.Body)
	}
	if f, err := e.db.ListFindingsByRun(t.Context(), store.ListFindingsByRunParams{OrgID: e.a.OrgID, RunID: e.a.ID}); err != nil || len(f) != 0 || e.status(t, e.a) != store.RunStatusTesting {
		t.Fatalf("a refused report must store nothing: %d findings (%v), run %s", len(f), err, e.status(t, e.a))
	}

	own := e.upload(t, e.tokA, e.a, "\x89PNG a")
	body := `{"findings":[` + bug[:len(bug)-1] + `,"evidence":["` + own.Id.String() + `"]}]}`
	rec := e.call(t, e.tokA, e.a, "POST", "/results", body, "res-1")
	var out RunnerOutcome
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &out) != nil ||
		out != (RunnerOutcome{Status: RunStatusTriaging, Findings: 1, NewFindings: 1}) || e.status(t, e.a) != store.RunStatusTriaging {
		t.Fatalf("results: %d %s", rec.Code, rec.Body)
	}
	again := e.call(t, e.tokA, e.a, "POST", "/results", body, "res-1")
	if again.Code != http.StatusOK || again.Body.String() != rec.Body.String() || again.Header().Get(replayedHeader) != "true" {
		t.Errorf("a retry of results must replay once the run moved on: %d %s", again.Code, again.Body)
	}
	if rec := e.call(t, e.tokA, e.a, "POST", "/results", `{"findings":[]}`, "res-1"); rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("reused key, different body: %d", rec.Code)
	}
	if rec := e.call(t, e.tokA, e.a, "POST", "/results", `{"findings":[]}`, "res-2"); rec.Code != http.StatusConflict {
		t.Errorf("results once the run moved on: %d", rec.Code)
	}
}

// TestRunnerResultsReplays: a finding's replays reach the store, for triage.
func TestRunnerResultsReplays(t *testing.T) {
	t.Parallel()
	e := newRunnerEnv(t)
	e.passBoot(t)
	body := `{"findings":[` + bug[:len(bug)-1] + `,"reproduction":{"attempts":2,"failures":1}}]}`
	if rec := e.call(t, e.tokA, e.a, "POST", "/results", body, ""); rec.Code != http.StatusOK {
		t.Fatalf("results: %d %s", rec.Code, rec.Body)
	}
	f, err := e.db.ListFindingsByRun(t.Context(), store.ListFindingsByRunParams{OrgID: e.a.OrgID, RunID: e.a.ID})
	if err != nil || len(f) != 1 || f[0].ReproAttempts == nil || *f[0].ReproAttempts != 2 || *f[0].ReproFailures != 1 {
		t.Errorf("stored with its replays: %+v, %v", f, err)
	}
}
