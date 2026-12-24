// Command worker runs August's background jobs (River, ADR-0004) until
// stopped: orchestrating runs, timing out stuck ones, triaging their
// findings, syncing GitHub repositories, proposing
// their august.yml, reporting runs to GitHub, sending
// sign-in and invite email, and housekeeping (.docs/03-architecture/control-plane.md#worker).
package main

import (
	"context"
	"os"
	"slices"

	"github.com/riverqueue/river"

	"github.com/august-dev/august/backend/internal/app"
	"github.com/august-dev/august/backend/internal/auth"
	"github.com/august-dev/august/backend/internal/blob"
	"github.com/august-dev/august/backend/internal/gateway"
	"github.com/august-dev/august/backend/internal/githubapp"
	"github.com/august-dev/august/backend/internal/invite"
	"github.com/august-dev/august/backend/internal/jobs"
	"github.com/august-dev/august/backend/internal/launch"
	"github.com/august-dev/august/backend/internal/mail"
	"github.com/august-dev/august/backend/internal/maintenance"
	"github.com/august-dev/august/backend/internal/models"
	"github.com/august-dev/august/backend/internal/orchestrator"
	"github.com/august-dev/august/backend/internal/secrets"
	"github.com/august-dev/august/backend/internal/setup"
	"github.com/august-dev/august/backend/internal/triage"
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
	mailer, err := mail.NewSMTP(d.Config.SMTPURL, d.Config.MailFrom)
	if err != nil {
		return err
	}
	gh := githubapp.New(githubapp.Options{
		Store: d.Store, Log: d.Log, Jobs: inserter, GitHub: d.Config.GitHub, DashboardURL: d.Config.PublicURL,
	})
	signIn := auth.New(auth.Options{Store: d.Store, Mailer: mailer, Log: d.Log, PublicURL: d.Config.PublicURL})
	invites := invite.New(invite.Options{Store: d.Store, Mailer: mailer, Log: d.Log, PublicURL: d.Config.PublicURL})

	launcher, err := newLauncher(ctx, d)
	if err != nil {
		return err
	}
	workers := river.NewWorkers()
	river.AddWorker(workers, &orchestrator.OrchestrateWorker{Store: d.Store, Jobs: inserter, Launcher: launcher, RunTimeout: d.Config.RunTimeout, Log: d.Log})
	river.AddWorker(workers, &orchestrator.ReapWorker{Store: d.Store, Jobs: inserter, RunTimeout: d.Config.RunTimeout, Log: d.Log})
	river.AddWorker(workers, &githubapp.SyncWorker{Service: gh})
	river.AddWorker(workers, &githubapp.SyncAllWorker{Service: gh})
	river.AddWorker(workers, &githubapp.ReportWorker{Service: gh})
	sec, err := secrets.New(d.Store, d.Config.SecretsKey)
	if err != nil {
		return err
	}
	llmGateway := gateway.New(d.Store, d.Config.LLM, models.New(models.Options{
		Store: d.Store, Secrets: sec, AllowPrivate: d.Config.LLM.AllowPrivate,
	}))
	river.AddWorker(workers, &setup.Worker{Service: setup.New(setup.Options{
		Store: d.Store, Jobs: inserter, GitHub: gh, Gateway: llmGateway, Log: d.Log,
	})})
	river.AddWorker(workers, &triage.Worker{Service: triage.New(triage.Options{
		Store: d.Store, Jobs: inserter, Gateway: llmGateway, Log: d.Log,
	})})
	river.AddWorker(workers, &auth.MagicLinkWorker{Service: signIn})
	river.AddWorker(workers, &invite.EmailWorker{Service: invites})
	river.AddWorker(workers, &maintenance.CleanupWorker{Store: d.Store, Log: d.Log})
	river.AddWorker(workers, &maintenance.RetentionWorker{Store: d.Store, Blobs: blob.New(d.Config.S3), Log: d.Log})

	periodic := slices.Concat(orchestrator.PeriodicJobs(), githubapp.PeriodicJobs(), maintenance.PeriodicJobs())
	client, err := jobs.NewWorker(d.Store, d.Log, workers, periodic)
	if err != nil {
		return err
	}
	return client.Run(ctx)
}

// newLauncher is the configured Launcher (AUGUST_LAUNCHER). Without one,
// runs stay booting until the reaper times them out.
func newLauncher(ctx context.Context, d app.Deps) (orchestrator.Launcher, error) {
	if d.Config.Launcher == nil {
		d.Log.WarnContext(ctx, "no launcher: cloud runs will not start (AUGUST_LAUNCHER)")
		return orchestrator.NoSandbox{}, nil
	}
	return launch.New(ctx, *d.Config.Launcher, d.Log)
}
