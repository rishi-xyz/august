package testutil

import (
	"context"
	"testing"

	"github.com/riverqueue/river"
	"github.com/riverqueue/river/rivertest"
	"github.com/riverqueue/river/rivertype"

	"github.com/august-dev/august/backend/internal/jobs"
	"github.com/august-dev/august/backend/internal/store"
)

// WorkJobs works every available job of w's kind once, the way River would,
// and marks each finished. It returns how many it worked; a job that fails
// fails the test.
func WorkJobs[T river.JobArgs](t testing.TB, s *store.Store, w river.Worker[T]) int {
	t.Helper()
	ctx := t.Context()
	var kind T
	client, err := river.NewClient(s.RiverDriver(), &river.Config{})
	if err != nil {
		t.Fatal(err)
	}
	res, err := client.JobList(ctx, river.NewJobListParams().Kinds(kind.Kind()).States(rivertype.JobStateAvailable).First(1000))
	if err != nil {
		t.Fatal(err)
	}
	worker := rivertest.NewWorker(t, s.RiverDriver(), &river.Config{}, w)
	for _, job := range res.Jobs {
		err := s.WithTx(ctx, func(tx *store.Tx) error {
			r, err := worker.WorkJob(context.WithoutCancel(ctx), t, tx.Pgx(), job)
			if err == nil && r.EventKind != river.EventKindJobCompleted {
				t.Fatalf("job %s %d ended as %s", job.Kind, job.ID, r.EventKind)
			}
			return err
		})
		if err != nil {
			t.Fatalf("work %s %d: %v", job.Kind, job.ID, err)
		}
	}
	return len(res.Jobs)
}

// NewInserter returns a job client that only inserts, on s.
func NewInserter(t testing.TB, s *store.Store) *jobs.Client {
	t.Helper()
	log, _ := NewLogger()
	q, err := jobs.NewInserter(s, log)
	if err != nil {
		t.Fatal(err)
	}
	return q
}
