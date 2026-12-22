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

	"github.com/google/uuid"

	"github.com/august-dev/august/runner/egress"
	"github.com/august-dev/august/runner/pipeline"
	"github.com/august-dev/august/runner/upload"
)

// Environment variables `august job` reads (pipeline.EnvRunID…), set by
// the control plane's worker when it starts the job container.
const (
	envRunID      = pipeline.EnvRunID
	envRunToken   = pipeline.EnvRunToken
	envDevGateway = pipeline.EnvDevGateway
)

// jobEnv is a cloud run's identity, read from the environment.
type jobEnv struct {
	runID         uuid.UUID
	token, apiURL string
	devGateway    string
}

// readJobEnv reads and checks the run's environment. The token is never
// repeated in an error.
func readJobEnv(getenv func(string) string) (jobEnv, error) {
	var e jobEnv
	var err error
	if e.runID, err = uuid.Parse(getenv(envRunID)); err != nil {
		return e, fmt.Errorf("%s must be the run's ID", envRunID)
	}
	if e.token = getenv(envRunToken); e.token == "" {
		return e, fmt.Errorf("%s is required", envRunToken)
	}
	if e.apiURL, err = upload.CheckBaseURL(getenv(envAPIURL)); err != nil {
		return e, fmt.Errorf("%s: %w", envAPIURL, err)
	}
	if e.devGateway = getenv(envDevGateway); e.devGateway != "" {
		if err := egress.CheckDevHost(e.devGateway); err != nil {
			return e, fmt.Errorf("%s: %w", envDevGateway, err)
		}
	}
	return e, nil
}

// runJob runs one cloud run: the command the control plane's worker starts
// in the runner container, with the run's token in the environment.
func runJob(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("job", flag.ContinueOnError)
	fs.SetOutput(stderr)
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return exitOK
		}
		return exitUsage
	}
	e, err := readJobEnv(os.Getenv)
	if err != nil {
		_, _ = fmt.Fprintln(stderr, "august job:", err)
		return exitUsage
	}
	work, err := os.MkdirTemp("", "august-job-")
	if err != nil {
		_, _ = fmt.Fprintln(stderr, "august job:", err)
		return exitError
	}
	defer func() { _ = os.RemoveAll(work) }()
	runnerImage, agentImage := pipeline.Images(version, os.Getenv)
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer stop()
	log := slog.New(slog.NewJSONHandler(stderr, nil)).With("run", e.runID)
	res, err := pipeline.Job(ctx, pipeline.JobOptions{
		RunID: e.runID, Token: e.token, APIURL: e.apiURL, WorkDir: work,
		RunnerImage: runnerImage, AgentImage: agentImage, DevGateway: e.devGateway, Log: log,
	})
	if err != nil {
		log.ErrorContext(ctx, "the runner failed", "error", err.Error())
		return exitError
	}
	if u := res.Uploaded; u != nil {
		_, _ = fmt.Fprintf(stdout, "august job: %s (%d findings, %d new)\n", u.Status, u.Findings, u.NewFindings)
	}
	return exitOK
}
