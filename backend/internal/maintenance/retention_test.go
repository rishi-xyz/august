package maintenance_test

import (
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/riverqueue/river"
	"github.com/riverqueue/river/rivertype"

	"github.com/august-dev/august/backend/internal/blob"
	"github.com/august-dev/august/backend/internal/jobs"
	"github.com/august-dev/august/backend/internal/maintenance"
	"github.com/august-dev/august/backend/internal/store"
	"github.com/august-dev/august/backend/internal/testutil"
)

type retentionEnv struct {
	url   string
	store *store.Store
	blobs *blob.Store
}

// run creates a run that finished daysAgo with status, and returns its ID.
func (e retentionEnv) run(t *testing.T, f testutil.Fixture, trigger store.RunTrigger, status store.RunStatus, daysAgo int) string {
	t.Helper()
	p := f.PushRun()
	if trigger == store.RunTriggerPullRequest {
		p.Trigger, p.PrNumber = trigger, new(int32(7))
	}
	r, err := e.store.CreateRun(t.Context(), p)
	if err != nil {
		t.Fatal(err)
	}
	testutil.ExecSQL(t, e.url, fmt.Sprintf(`UPDATE runs SET status = '%s', started_at = now() - interval '%d days 1 hour',
		finished_at = now() - interval '%d days' WHERE id = '%s'`, status, daysAgo, daysAgo, r.ID))
	return r.ID.String()
}

// artifact stores an object for run and records it, uploaded or not, as
// prepared hoursAgo; it returns the object key.
func (e retentionEnv) artifact(t *testing.T, f testutil.Fixture, run string, uploaded bool, hoursAgo int) string {
	t.Helper()
	key := fmt.Sprintf("orgs/%s/runs/%s/%d", f.Org.ID, run, time.Now().UnixNano())
	testutil.PutObject(t, e.blobs, key, "x")
	uploadedAt := "NULL"
	if uploaded {
		uploadedAt = "now()"
	}
	testutil.ExecSQL(t, e.url, fmt.Sprintf(`INSERT INTO artifacts (org_id, run_id, kind, s3_key, name, content_type, bytes, sha256, uploaded_at, created_at)
		VALUES ('%s', '%s', 'log', '%s', 'log.txt', 'text/plain', 1, decode(repeat('00', 32), 'hex'), %s, now() - interval '%d hours')`,
		f.Org.ID, run, key, uploadedAt, hoursAgo))
	return key
}

func (e retentionEnv) exists(t *testing.T, key string) bool {
	t.Helper()
	_, err := e.blobs.Head(t.Context(), key)
	if err != nil && !errors.Is(err, blob.ErrNotFound) {
		t.Fatal(err)
	}
	return err == nil
}

func TestRetention(t *testing.T) {
	t.Parallel()
	e := retentionEnv{url: testutil.NewDatabase(t), blobs: blob.New(testutil.NewS3(t))}
	e.store = testutil.OpenStore(t, e.url)
	free, team := testutil.NewFixture(t, e.store, "free", 1), testutil.NewFixture(t, e.store, "team", 2)
	testutil.ExecSQL(t, e.url, fmt.Sprintf("UPDATE orgs SET plan = 'team' WHERE id = '%s'", team.Org.ID))

	pr, push, pull := store.RunTriggerPullRequest, store.RunTriggerPush, store.RunStatusPassed
	oldBaseline := e.run(t, free, push, pull, 20)
	expired := e.run(t, free, pr, store.RunStatusFailed, 8)
	baseline := e.run(t, free, push, pull, 10)
	recent := e.run(t, free, pr, pull, 6)
	teamRun := e.run(t, team, pr, pull, 8)
	expiredKey := e.artifact(t, free, expired, true, 200)
	staleKey := e.artifact(t, free, recent, false, 25)
	pendingKey := e.artifact(t, free, recent, false, 1)
	keptKey := e.artifact(t, team, teamRun, true, 200)

	log, _ := testutil.NewLogger()
	w := &maintenance.RetentionWorker{Store: e.store, Blobs: e.blobs, Log: log}
	if err := w.Work(t.Context(), &river.Job[jobs.Retention]{JobRow: &rivertype.JobRow{}}); err != nil {
		t.Fatal(err)
	}
	for id, want := range map[string]int64{oldBaseline: 0, expired: 0, baseline: 1, recent: 1, teamRun: 1} {
		if n := testutil.QueryInt(t, e.url, "SELECT count(*) FROM runs WHERE id = '"+id+"'"); n != want {
			t.Errorf("run %s: %d rows, want %d", id, n, want)
		}
	}
	for key, want := range map[string]bool{expiredKey: false, staleKey: false, pendingKey: true, keptKey: true} {
		if got := e.exists(t, key); got != want {
			t.Errorf("object %s exists = %v, want %v", key, got, want)
		}
		if n := testutil.QueryInt(t, e.url, "SELECT count(*) FROM artifacts WHERE s3_key = '"+key+"'"); (n == 1) != want {
			t.Errorf("artifact row %s: %d, want present=%v", key, n, want)
		}
	}
}
