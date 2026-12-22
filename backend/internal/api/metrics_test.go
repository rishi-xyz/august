package api

import (
	"net/http"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/august-dev/august/backend/internal/store"
)

// finished stores a run of repo that ended with status, daysAgo days ago at
// noon UTC, after taking seconds and costing cost; a finding for each kind
// and fingerprint in found.
func (e runsEnv) finished(t *testing.T, repo Repo, status store.RunStatus, daysAgo, seconds int, cost string, found ...[2]string) {
	t.Helper()
	ctx := t.Context()
	org := e.me(t, e.owner.session).Orgs[0].Id
	run, err := e.db.CreateRun(ctx, store.CreateRunParams{
		OrgID: org, RepoID: repo.Id, Trigger: store.RunTriggerPush, HeadSha: "0123456789012345678901234567890123456789", Branch: "main", Mode: store.RunModeCloud,
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range found {
		if _, err := e.db.CreateFinding(ctx, store.CreateFindingParams{
			OrgID: org, RepoID: repo.Id, RunID: run.ID, Phase: store.PhaseFlows, Kind: store.FindingKind(f[0]), Severity: store.SeverityLow,
			Title: f[1], Fingerprint: f[1], Location: []byte("{}"), ReproSteps: []string{}, Confidence: 1, IsNew: true,
		}); err != nil {
			t.Fatal(err)
		}
	}
	end := time.Now().UTC().Truncate(day).AddDate(0, 0, -daysAgo).Add(12 * time.Hour)
	if err := e.db.WithTx(ctx, func(tx *store.Tx) error {
		_, err := tx.Pgx().Exec(ctx, `UPDATE runs SET status = $1, started_at = $2, finished_at = $3, cost_usd = $4 WHERE id = $5`,
			status, end.Add(-time.Duration(seconds)*time.Second), end, cost, run.ID)
		return err
	}); err != nil {
		t.Fatal(err)
	}
}

func TestMetrics(t *testing.T) {
	t.Parallel()
	e := newRunsEnv(t)
	bugs := [2]string{"bug", "fp-1"}
	e.finished(t, e.web, store.RunStatusPassed, 0, 100, "0.10", [2]string{"flaky", "fp-flaky"})
	e.finished(t, e.web, store.RunStatusFailed, 0, 300, "0.30", bugs)
	e.finished(t, e.web, store.RunStatusFailed, 2, 200, "0.20", bugs)
	e.finished(t, e.web, store.RunStatusTimedOut, 2, 9000, "0.05")
	e.finished(t, e.api, store.RunStatusPassed, 20, 50, "1", bugs)
	e.finished(t, e.web, store.RunStatusCanceled, 0, 10, "5")
	e.finished(t, e.web, store.RunStatusPassed, 1, 77, "3")
	if err := e.db.WithTx(t.Context(), func(tx *store.Tx) error { // dry runs do not count
		_, err := tx.Pgx().Exec(t.Context(), `UPDATE runs SET trigger = 'manual', dry_run_config = 'version: 1' WHERE cost_usd = 3`)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	get := func(query string) *Metrics {
		return viewerGet(t, e, "/v1/orgs/acme/metrics"+query, &Metrics{})
	}

	week := get("?range=week")
	if len(week.Points) != 7 || week.BucketDays != 1 || week.KeptDays != 7 {
		t.Fatalf("week = %+v", week)
	}
	wantPoint(t, "today", week.Points[6], MetricsPoint{Runs: 2, Passed: 1, Failed: 1, Flaky: 1, CostUsd: "0.400000", NewProblems: 2}, 200)
	wantPoint(t, "yesterday", week.Points[5], MetricsPoint{CostUsd: "0.000000"}, 0)
	wantPoint(t, "two days ago", week.Points[4], MetricsPoint{Runs: 2, Failed: 1, CostUsd: "0.250000", NewProblems: 1}, 200)
	// fp-1 is one problem of the web app, however many runs found it.
	wantPoint(t, "the week", week.Total, MetricsPoint{Runs: 4, Passed: 1, Failed: 2, Flaky: 1, CostUsd: "0.650000", NewProblems: 2}, 200)

	month := get("")
	if len(month.Points) != 30 || month.Total.Runs != 5 || month.Total.NewProblems != 3 || month.Points[9].Runs != 1 {
		t.Errorf("month = %+v", month)
	}
	quarter := get("?range=quarter&repo_id=" + e.api.Id.String())
	if len(quarter.Points) != 13 || quarter.BucketDays != 7 || quarter.Total.Runs != 1 || quarter.Points[10].Runs != 1 {
		t.Errorf("quarter of api = %+v", quarter)
	}
}

// wantPoint compares a period's counts, and its median; 0 is none.
func wantPoint(t *testing.T, name string, got, want MetricsPoint, median float64) {
	t.Helper()
	if (got.MedianSeconds == nil) != (median == 0) || got.MedianSeconds != nil && *got.MedianSeconds != median {
		t.Errorf("%s: median = %v, want %v", name, got.MedianSeconds, median)
	}
	got.MedianSeconds, got.StartsAt = nil, time.Time{}
	if got != want {
		t.Errorf("%s = %+v, want %+v", name, got, want)
	}
}

func TestMetricsRefuses(t *testing.T) {
	t.Parallel()
	e := newRunsEnv(t)
	if got := e.as(t, e.viewer, req{method: "GET", path: "/v1/orgs/acme/metrics?range=year"}); got != http.StatusBadRequest {
		t.Errorf("unknown range: %d, want 400", got)
	}
	if got := viewerGet(t, e, "/v1/orgs/acme/metrics?repo_id="+uuid.NewString(), &Metrics{}); got.Total.Runs != 0 {
		t.Errorf("another org's repository = %+v", got.Total)
	}
	if got := e.as(t, e.newUser(t, "stranger@example.com"), req{method: "GET", path: "/v1/orgs/acme/metrics"}); got != http.StatusNotFound {
		t.Errorf("a stranger: %d, want 404", got)
	}
}
