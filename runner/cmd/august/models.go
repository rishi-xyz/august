package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"

	"github.com/august-dev/august/runner/llm"
)

// runModels checks the configured model provider: one small tool call to
// each model the agent would use.
func runModels(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("models", flag.ContinueOnError)
	fs.SetOutput(stderr)
	if err := fs.Parse(args); err != nil {
		return exitUsage
	}
	p, err := llm.FromEnv(os.Getenv)
	if err != nil {
		_, _ = fmt.Fprintln(stderr, "august models:", err)
		return exitUsage
	}
	if p == nil {
		_, _ = fmt.Fprintf(stderr, "august models: no model provider is configured; set %s and %s\n", llm.EnvProvider, llm.EnvKey)
		return exitUsage
	}
	_, _ = fmt.Fprintf(stdout, "%s at %s\n", p.Name, p.BaseURL)
	for _, purpose := range llm.Purposes() {
		_, _ = fmt.Fprintf(stdout, "  %-8s %s\n", purpose, p.Models[purpose])
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer stop()
	code := exitOK
	for _, r := range llm.NewClient(p).ProbeModels(ctx) {
		if r.Err == nil {
			_, _ = fmt.Fprintf(stdout, "ok    %s (%.1f s, $%s)\n", r.Model, r.Call.Latency.Seconds(), r.Call.Cost)
			continue
		}
		code = exitFailed
		_, _ = fmt.Fprintf(stdout, "FAIL  %s: %v\n", r.Model, r.Err)
		if up, ok := errors.AsType[*llm.Upstream](r.Err); ok {
			_, _ = fmt.Fprintf(stdout, "      %.500s\n", up.Body)
		}
	}
	return code
}
