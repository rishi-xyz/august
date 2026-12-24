package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/august-dev/august/runner/egress"
	"github.com/august-dev/august/runner/llm"
	"github.com/august-dev/august/runner/pipeline"
	"github.com/august-dev/august/runner/result"
	"github.com/august-dev/august/runner/upload"
)

// Environment variables `august run` reads. Secrets come only from the
// environment, never flags, so they stay out of process listings and logs.
const (
	// envToken is an org API token; with it, results go to the dashboard
	// (checklist 6.3). Without it, the report is local only.
	envToken = "AUGUST_TOKEN"
	// envAPIURL is the August API's origin, required with envToken. There
	// is no default: a token must only ever go where its owner points it.
	envAPIURL = pipeline.EnvAPIURL
	// envLLMBudget caps what one run spends on model calls, in USD.
	envLLMBudget = "AUGUST_LLM_BUDGET_USD"
)

// uploadTarget reads where a run's results go from the environment: an
// org API token and the API's origin, or both empty for a local report
// only. A malformed token or URL is refused before anything is sent.
func uploadTarget(getenv func(string) string) (token, apiURL string, err error) {
	token, raw := getenv(envToken), getenv(envAPIURL)
	if token == "" {
		if raw != "" {
			return "", "", fmt.Errorf("%s is set but %s is not: set both to upload, or neither for a local report", envAPIURL, envToken)
		}
		return "", "", nil
	}
	if err := upload.CheckToken(token); err != nil {
		return "", "", fmt.Errorf("%s: %w", envToken, err)
	}
	if raw == "" {
		return "", "", fmt.Errorf("%s is required with %s", envAPIURL, envToken)
	}
	if apiURL, err = upload.CheckBaseURL(raw); err != nil {
		return "", "", fmt.Errorf("%s: %w", envAPIURL, err)
	}
	return token, apiURL, nil
}

// modelProvider reads the customer's model provider from the environment, as
// the run's sandbox reaches it; nil means none. private is the host:port of
// one that is not public, such as Ollama on this machine: the agent's
// proxy lets that single address through.
func modelProvider(getenv func(string) string) (p *llm.Provider, private string, err error) {
	if p, err = llm.FromEnv(getenv); err != nil || p == nil {
		return nil, "", err
	}
	if p, private, err = p.ForSandbox(); err != nil || private == "" {
		return p, "", err
	}
	if err := egress.CheckDevHost(private); err != nil {
		return nil, "", fmt.Errorf("%s: %w", llm.EnvBaseURL, err)
	}
	return p, private, nil
}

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
	token, apiURL, err := uploadTarget(os.Getenv)
	if err != nil {
		_, _ = fmt.Fprintln(stderr, "august run:", err)
		return exitUsage
	}
	reg, err := identity(os.Getenv, token != "")
	if err != nil {
		_, _ = fmt.Fprintln(stderr, "august run:", err)
		return exitUsage
	}
	// With a model the agent heals and explores; without one, approved
	// flows are replayed as they are.
	provider, private, err := modelProvider(os.Getenv)
	if err != nil {
		_, _ = fmt.Fprintln(stderr, "august run:", err)
		return exitUsage
	}
	runnerImage, agentImage := pipeline.Images(version, os.Getenv)
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer stop()
	res, err := pipeline.Run(ctx, pipeline.Options{
		Root: rp.root, Config: rp.config, Reasons: rp.reasons, ConfigFile: rp.file, OutDir: *out,
		RunnerImage: runnerImage, AgentImage: agentImage, Token: token, APIURL: apiURL, Register: reg,
		LLM: provider, DevGateway: private, LLMBudgetUSD: os.Getenv(envLLMBudget), Getenv: os.LookupEnv,
		Log: slog.New(slog.NewJSONHandler(stderr, nil)),
	})
	if err != nil {
		if res != nil && res.Report != "" {
			_, _ = fmt.Fprintln(stdout, "report:", res.Report)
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
	if u := res.Uploaded; u != nil {
		// The exit code is this machine's verdict, the stricter one: the
		// dashboard's discounts findings the repository already had.
		_, _ = fmt.Fprintf(stdout, "dashboard: %s (%d findings, %d new)\n", u.Status, u.Findings, u.NewFindings)
	}
	for _, n := range res.Notes {
		// One line each, never at a line's start: the text may be the app's.
		_, _ = fmt.Fprintln(stderr, "august: note:", strings.Join(strings.Fields(n), " "))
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
