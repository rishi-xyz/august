package maintenance_test

import (
	"testing"
	"time"

	"github.com/riverqueue/river"
	"github.com/riverqueue/river/rivertype"

	"github.com/august-dev/august/backend/internal/jobs"
	"github.com/august-dev/august/backend/internal/maintenance"
	"github.com/august-dev/august/backend/internal/testutil"
)

func TestCleanup(t *testing.T) {
	t.Parallel()
	url := testutil.NewDatabase(t)
	s := testutil.OpenStore(t, url)
	log, _ := testutil.NewLogger()
	// Each table gets one row that must go and one that must stay.
	testutil.ExecSQL(t, url, `
		INSERT INTO users (id, email) VALUES ('0190b3f4-0000-7000-8000-000000000001', 'a@example.com');
		INSERT INTO sessions (user_id, token_hash, expires_at) VALUES
		  ('0190b3f4-0000-7000-8000-000000000001', decode(repeat('01', 32), 'hex'), now() - interval '1 minute'),
		  ('0190b3f4-0000-7000-8000-000000000001', decode(repeat('02', 32), 'hex'), now() + interval '1 day');
		INSERT INTO login_tokens (token_hash, email, expires_at) VALUES
		  (decode(repeat('03', 32), 'hex'), 'a@example.com', now() - interval '1 minute'),
		  (decode(repeat('04', 32), 'hex'), 'a@example.com', now() + interval '10 minutes');
		INSERT INTO webhook_deliveries (delivery_id, event, received_at) VALUES
		  ('old', 'push', now() - interval '8 days'), ('recent', 'push', now() - interval '6 days');
		INSERT INTO rate_limits (key, window_start, hits) VALUES
		  ('x:old', now() - interval '2 days', 1), ('x:now', now(), 1);
	`)
	w := &maintenance.CleanupWorker{Store: s, Log: log}
	job := &river.Job[jobs.Cleanup]{JobRow: &rivertype.JobRow{}}
	if err := w.Work(t.Context(), job); err != nil {
		t.Fatal(err)
	}
	for table, want := range map[string]int64{"sessions": 1, "login_tokens": 1, "webhook_deliveries": 1, "rate_limits": 1} {
		if n := testutil.QueryInt(t, url, "SELECT count(*) FROM "+table); n != want {
			t.Errorf("%s has %d rows after cleanup, want %d", table, n, want)
		}
	}
	if n := testutil.QueryInt(t, url, "SELECT count(*) FROM webhook_deliveries WHERE delivery_id = 'recent'"); n != 1 {
		t.Error("cleanup deleted a delivery GitHub may still redeliver")
	}

	// Later, everything has expired.
	w.Now = func() time.Time { return time.Now().Add(8 * 24 * time.Hour) }
	if err := w.Work(t.Context(), job); err != nil {
		t.Fatal(err)
	}
	if n := testutil.QueryInt(t, url, "SELECT (SELECT count(*) FROM sessions) + (SELECT count(*) FROM login_tokens) + (SELECT count(*) FROM webhook_deliveries) + (SELECT count(*) FROM rate_limits)"); n != 0 {
		t.Errorf("%d rows left after everything expired", n)
	}
}
