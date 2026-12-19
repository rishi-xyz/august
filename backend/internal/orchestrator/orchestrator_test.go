package orchestrator_test

import (
	"context"
	"errors"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/rivertest"
	"github.com/riverqueue/river/rivertype"

	"github.com/august-dev/august/backend/internal/jobs"
	"github.com/august-dev/august/backend/internal/orchestrator"
	"github.com/august-dev/august/backend/internal/store"
	"github.com/august-dev/august/backend/internal/testutil"
	"github.com/august-dev/august/backend/internal/token"
)

const (
	queued    = store.RunStatusQueued
	booting   = store.RunStatusBooting
	inTesting = store.RunStatusTesting
	triaging  = store.RunStatusTriaging
	reporting = store.RunStatusReporting
	passed    = store.RunStatusPassed
	failed    = store.RunStatusFailed
	blocked   = store.RunStatusBlocked
	canceled  = store.RunStatusCanceled
	timedOut  = store.RunStatusTimedOut
)

// TestStateMachine mirrors the diagram in control-plane.md edge by edge.
func TestStateMachine(t *testing.T) {
	t.Parallel()
	edges := [][2]store.RunStatus{
		{queued, booting},
		{booting, blocked},
		{booting, inTesting},
		{inTesting, triaging},
		{triaging, reporting},
		{reporting, passed},
		{reporting, failed},
		{queued, canceled},
		{booting, canceled},
		{inTesting, canceled},
		{booting, timedOut},
		{inTesting, timedOut},
	}
	for _, from := range store.AllRunStatusValues() {
		for _, to := range store.AllRunStatusValues() {
			want := slices.Contains(edges, [2]store.RunStatus{from, to})
			if got := orchestrator.Legal(from, to); got != want {
				t.Errorf("Legal(%s, %s) = %v, want %v", from, to, got, want)
			}
		}
	}
	for _, s := range store.AllRunStatusValues() {
		want := slices.Contains([]store.RunStatus{passed, failed, blocked, canceled, timedOut}, s)
		if orchestrator.Finished(s) != want {
			t.Errorf("Finished(%s) = %v, want %v", s, !want, want)
		}
	}
}

type env struct {
	store *store.Store
	dbURL string
	jobs  *jobs.Client
	f     testutil.Fixture
}

func newEnv(t *testing.T) env {
	t.Helper()
	url := testutil.NewDatabase(t)
	s := testutil.OpenStore(t, url)
	log, _ := testutil.NewLogger()
	q, err := jobs.NewInserter(s, log)
	if err != nil {
		t.Fatal(err)
	}
	return env{store: s, dbURL: url, jobs: q, f: testutil.NewFixture(t, s, "acme", 1)}
}

// create makes a run through the orchestrator; pr = 0 means a push run.
func (e env) create(t *testing.T, pr int32) store.Run {
	t.Helper()
	p := e.f.PushRun()
	if pr != 0 {
		p.Trigger, p.PrNumber = store.RunTriggerPullRequest, &pr
	}
	var run store.Run
	err := e.store.WithTx(t.Context(), func(tx *store.Tx) error {
		var err error
		run, err = orchestrator.CreateRun(t.Context(), tx, e.jobs, p)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return run
}

// move applies one Transition in its own transaction.
func (e env) move(t *testing.T, run store.Run, to store.RunStatus) (store.Run, error) {
	t.Helper()
	return testutil.Move(t, e.store, e.jobs, run, to)
}

func (e env) get(t *testing.T, id uuid.UUID) store.Run {
	t.Helper()
	r, err := e.store.GetRun(t.Context(), store.GetRunParams{OrgID: e.f.Org.ID, ID: id})
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestTransition(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	run := e.create(t, 0)
	if _, err := e.move(t, run, passed); !errors.Is(err, orchestrator.ErrIllegal) {
		t.Errorf("queued → passed: %v, want ErrIllegal", err)
	}
	moved, err := e.move(t, run, booting)
	if err != nil || moved.Status != booting || moved.StartedAt == nil {
		t.Fatalf("queued → booting = %+v, %v", moved, err)
	}
	if _, err := e.move(t, run, canceled); !errors.Is(err, orchestrator.ErrStale) {
		t.Errorf("move from a stale copy: %v, want ErrStale", err)
	}
	// One report for the new run and one for the move; failed moves report nothing.
	report := rivertest.ExpectedJob{Args: jobs.ReportRun{}}
	rivertest.RequireManyInserted(t.Context(), t, e.store.RiverDriver(), []rivertest.ExpectedJob{report, report})
}

func TestCreateRunSupersedesOlderPRRuns(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	first := e.create(t, 7)
	if _, err := e.move(t, first, booting); err != nil {
		t.Fatal(err)
	}
	other := e.create(t, 8)
	second := e.create(t, 7)
	push := e.create(t, 0)
	if got := e.get(t, first.ID).Status; got != canceled {
		t.Errorf("older run of PR 7 is %s, want canceled", got)
	}
	for _, r := range []store.Run{other, second, push} {
		if got := e.get(t, r.ID).Status; got != queued {
			t.Errorf("run %v is %s, want queued", r.PrNumber, got)
		}
	}
}

func TestCancel(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	cancel := func(r store.Run) (store.Run, error) {
		var out store.Run
		err := e.store.WithTx(t.Context(), func(tx *store.Tx) error {
			var err error
			out, err = orchestrator.Cancel(t.Context(), tx, e.jobs, r)
			return err
		})
		return out, err
	}
	run := e.create(t, 0)
	if done, err := cancel(run); err != nil || done.Status != canceled {
		t.Fatalf("cancel queued = %+v, %v", done, err)
	}
	if _, err := cancel(run); !errors.Is(err, orchestrator.ErrNotCancelable) {
		t.Errorf("cancel twice: %v", err)
	}
	r := e.create(t, 0)
	for _, s := range []store.RunStatus{booting, inTesting, triaging} {
		if r, _ = e.move(t, r, s); r.Status != s {
			t.Fatalf("setup: run is %s", r.Status)
		}
	}
	if _, err := cancel(r); !errors.Is(err, orchestrator.ErrNotCancelable) {
		t.Errorf("cancel triaging: %v", err)
	}
}

func TestRegisterSelfHosted(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	cloud := e.create(t, 7)
	p := e.f.PushRun()
	pr := int32(7)
	p.Trigger, p.PrNumber = store.RunTriggerPullRequest, &pr
	var run store.Run
	err := e.store.WithTx(t.Context(), func(tx *store.Tx) error {
		var err error
		run, err = orchestrator.RegisterSelfHosted(t.Context(), tx, e.jobs, p)
		return err
	})
	if err != nil || run.Status != booting || run.Mode != store.RunModeSelfhosted || run.StartedAt == nil {
		t.Fatalf("register = %+v, %v", run, err)
	}
	if got := e.get(t, cloud.ID).Status; got != canceled {
		t.Errorf("the PR's older run is %s, want canceled", got)
	}
	// Only the cloud run has an orchestrate job: the self-hosted runner is
	// already running, so nothing must launch a sandbox for it.
	rivertest.RequireManyInserted(t.Context(), t, e.store.RiverDriver(), []rivertest.ExpectedJob{
		{Args: jobs.OrchestrateRun{}},
	})

	tok, expires, err := orchestrator.MintToken(t.Context(), e.store.Queries, run, time.Hour)
	if d := time.Until(expires); err != nil || d < 69*time.Minute || d > 70*time.Minute {
		t.Fatalf("MintToken = %v, expires in %v", err, d)
	}
	if got, err := e.store.GetRunByToken(t.Context(), token.Hash(tok)); err != nil || got.ID != run.ID {
		t.Errorf("the minted token must name its run: %v %v", got.ID, err)
	}
}

// launcher records launches and fails with err.
type launcher struct {
	mu     sync.Mutex
	runs   []uuid.UUID
	tokens []string
	err    error
	done   chan struct{}
}

func (l *launcher) Launch(_ context.Context, run store.Run, tok string) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.runs = append(l.runs, run.ID)
	l.tokens = append(l.tokens, tok)
	if l.done != nil && len(l.runs) == 1 {
		close(l.done)
	}
	return l.err
}

func job[T river.JobArgs](args T) *river.Job[T] {
	return &river.Job[T]{JobRow: &rivertype.JobRow{}, Args: args}
}

func TestOrchestrateWorker(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	log, _ := testutil.NewLogger()
	l := &launcher{}
	w := &orchestrator.OrchestrateWorker{Store: e.store, Jobs: e.jobs, Launcher: l, RunTimeout: time.Hour, Log: log}
	work := func(r store.Run) error {
		return w.Work(t.Context(), job(jobs.OrchestrateRun{OrgID: r.OrgID, RunID: r.ID}))
	}

	run := e.create(t, 0)
	if err := work(run); err != nil || e.get(t, run.ID).Status != booting {
		t.Fatalf("work = %v, status %s; want booting", err, e.get(t, run.ID).Status)
	}
	if err := work(run); err != nil || len(l.runs) != 2 {
		t.Errorf("a retry after a crash must launch again: err %v, launches %d", err, len(l.runs))
	}
	if _, err := e.store.GetRunByToken(t.Context(), token.Hash(l.tokens[0])); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("a relaunch must revoke the first token: %v", err)
	}
	if got, err := e.store.GetRunByToken(t.Context(), token.Hash(l.tokens[1])); err != nil || got.ID != run.ID {
		t.Errorf("the launched token must name its run: %v %v", got.ID, err)
	}

	gone := e.create(t, 0)
	if _, err := e.move(t, gone, canceled); err != nil {
		t.Fatal(err)
	}
	if err := work(gone); err != nil || len(l.runs) != 2 {
		t.Errorf("a canceled run was launched: err %v, launches %d", err, len(l.runs))
	}

	l.err = errors.New("docker down")
	if err := work(e.create(t, 0)); err == nil || errors.Is(err, orchestrator.ErrNoSandbox) {
		t.Errorf("a launch failure must return an error for River to retry: %v", err)
	}

	none := &orchestrator.OrchestrateWorker{Store: e.store, Jobs: e.jobs, Launcher: orchestrator.NoSandbox{}, Log: log}
	var cancelErr *river.JobCancelError
	if err := none.Work(t.Context(), job(jobs.OrchestrateRun{OrgID: e.f.Org.ID, RunID: e.create(t, 0).ID})); !errors.As(err, &cancelErr) {
		t.Errorf("without a sandbox provider the job must be cancelled, not retried: %v", err)
	}
}

func TestReapWorker(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	log, _ := testutil.NewLogger()
	stuck, recent, idle := e.create(t, 0), e.create(t, 0), e.create(t, 0)
	for _, r := range []store.Run{stuck, recent} {
		if _, err := e.move(t, r, booting); err != nil {
			t.Fatal(err)
		}
	}
	testutil.ExecSQL(t, e.dbURL, "UPDATE runs SET started_at = now() - interval '2 hours' WHERE id = '"+stuck.ID.String()+"'")

	w := &orchestrator.ReapWorker{Store: e.store, Jobs: e.jobs, RunTimeout: time.Hour, Log: log}
	if err := w.Work(t.Context(), job(jobs.ReapRuns{})); err != nil {
		t.Fatal(err)
	}
	for r, want := range map[uuid.UUID]store.RunStatus{stuck.ID: timedOut, recent.ID: booting, idle.ID: queued} {
		if got := e.get(t, r).Status; got != want {
			t.Errorf("run %s is %s, want %s", r, got, want)
		}
	}
}

// TestRiverRunsJobs checks the wiring end to end: a run created in a
// transaction is picked up by a real River worker.
func TestRiverRunsJobs(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	log, _ := testutil.NewLogger()
	l := &launcher{done: make(chan struct{})}
	workers := river.NewWorkers()
	river.AddWorker(workers, &orchestrator.OrchestrateWorker{Store: e.store, Jobs: e.jobs, Launcher: l, Log: log})
	river.AddWorker(workers, &orchestrator.ReapWorker{Store: e.store, Jobs: e.jobs, RunTimeout: time.Hour, Log: log})
	worker, err := jobs.NewWorker(e.store, log, workers, orchestrator.PeriodicJobs())
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	stopped := make(chan error, 1)
	go func() { stopped <- worker.Run(ctx) }()

	run := e.create(t, 0)
	select {
	case <-l.done:
	case <-time.After(15 * time.Second):
		t.Fatal("River did not run the orchestrate job")
	}
	cancel()
	if err := <-stopped; err != nil {
		t.Fatalf("Run: %v", err)
	}
	if got := e.get(t, run.ID).Status; got != booting {
		t.Errorf("run is %s, want booting", got)
	}
}
