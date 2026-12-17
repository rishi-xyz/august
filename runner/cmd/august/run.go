package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/august-dev/august/runner/pipeline"
	"github.com/august-dev/august/runner/result"
)

// Environment variables `august run` reads. Secrets come only from the
// environment, never flags, so they stay out of process listings and logs.
const (
	// envToken is an org API token; with it, results go to the dashboard
	// (checklist 6.3). Without it, the report is local only.
	envToken = "AUGUST_TOKEN"
)

// runRun runs the whole pipeline on a checkout: the self-hosted mode.
func runRun(args []string, stdout, stderr io.Writer) int {
	var out *string
	rp, rf, code := openCommand("run", args, stdout, stderr, func(fs *flag.FlagSet) {
		out = fs.String("out", "august-report", "directory for the report")
	})
	if rp == nil {
		return code
	}
	defer func() { _ = rp.root.Close() }()
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer stop()
	token := os.Getenv(envToken)
	res, err := pipeline.Run(ctx, pipeline.Options{
		Root: rp.root, Config: rp.config, Reasons: rp.reasons, ConfigFile: rp.file,
		OutDir: *out, Version: version, Token: token, Getenv: os.LookupEnv,
		Log: slog.New(slog.NewJSONHandler(stderr, nil)),
	})
	if err != nil {
		if errors.Is(err, pipeline.ErrNotImplemented) {
			_, _ = fmt.Fprintln(stderr, "august run:", err)
			return exitNotImplemented
		}
		_, _ = fmt.Fprintln(stderr, "august run: the runner failed:", err)
		return exitError
	}
	return reportResult(stdout, stderr, rf, res)
}

// reportResult prints a finished run's outcome and turns it into the exit
// code.
func reportResult(stdout, stderr io.Writer, rf repoFlags, res *pipeline.Result) int {
	if res.Report != "" {
		_, _ = fmt.Fprintln(stdout, "report:", res.Report)
	}
	if res.Status == pipeline.StatusPassed {
		_, _ = fmt.Fprintln(stdout, "august: passed")
		return exitOK
	}
	if b := res.Blocker; b != nil {
		reportBlocker(rf.problems(stdout, stderr), rf, *b)
	}
	_, _ = fmt.Fprintln(stderr, "august: failed")
	return exitFailed
}

// reportBlocker prints why the app could not be tested.
func reportBlocker(w io.Writer, rf repoFlags, b result.Blocker) {
	if rf.annotate == "github" {
		githubError(w, rf.dir, 0, "August: "+b.Title, b.Detail+"\n\nSuggested fix: "+b.SuggestedFix)
		return
	}
	_, _ = fmt.Fprintf(w, "blocked at %s: %s\n%s\nSuggested fix: %s\n", b.Step, b.Title, b.Detail, b.SuggestedFix)
}
