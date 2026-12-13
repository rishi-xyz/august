// Command worker runs August's background jobs (River, ADR-0004) until
// stopped: orchestrating runs, timing out stuck ones, syncing GitHub
// repositories and reporting runs to GitHub
// (.docs/03-architecture/control-plane.md#worker).
package main

import (
	"context"
	"os"

	"github.com/riverqueue/river"

	"github.com/august-dev/august/backend/internal/app"
	"github.com/august-dev/august/backend/internal/githubapp"
	"github.com/august-dev/august/backend/internal/jobs"
	"github.com/august-dev/august/backend/internal/orchestrator"
)

func main() {
	os.Exit(app.Main("worker", work))
}

// work runs the job workers until ctx is canceled.
func work(ctx context.Context, d app.Deps) error {
	inserter, err := jobs.NewInserter(d.Store, d.Log)
	if err != nil {
		return err
	}
	gh := githubapp.New(githubapp.Options{
		Store: d.Store, Log: d.Log, Jobs: inserter, GitHub: d.Config.GitHub, DashboardURL: d.Config.PublicURL,
	})

	workers := river.NewWorkers()
	// Sandbox providers arrive in checklist 3.1; until then runs stay
	// booting and the reaper times them out.
	river.AddWorker(workers, &orchestrator.OrchestrateWorker{Store: d.Store, Jobs: inserter, Launcher: orchestrator.NoSandbox{}, Log: d.Log})
	river.AddWorker(workers, &orchestrator.ReapWorker{Store: d.Store, Jobs: inserter, RunTimeout: d.Config.RunTimeout, Log: d.Log})
	river.AddWorker(workers, &githubapp.SyncWorker{Service: gh})
	river.AddWorker(workers, &githubapp.ReportWorker{Service: gh})

	client, err := jobs.NewWorker(d.Store, d.Log, workers, orchestrator.PeriodicJobs())
	if err != nil {
		return err
	}
	return client.Run(ctx)
}
