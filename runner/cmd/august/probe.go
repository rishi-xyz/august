package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"time"

	"github.com/august-dev/august/runner/health"
)

// runProbe waits for a URL to answer 2xx; exit 0 when it does, 1 on timeout.
func runProbe(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("probe", flag.ContinueOnError)
	fs.SetOutput(stderr)
	url := fs.String("url", "", "URL that must answer 2xx (required)")
	timeout := fs.Duration("timeout", 2*time.Minute, "how long to wait")
	interval := fs.Duration("interval", time.Second, "time between attempts")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if *url == "" {
		_, _ = fmt.Fprintln(stderr, "august probe: -url is required")
		return 2
	}
	ctx, cancel := context.WithTimeout(context.Background(), *timeout)
	defer cancel()
	if err := health.Check(ctx, *url, *interval); err != nil {
		_, _ = fmt.Fprintln(stderr, "august probe:", err)
		return 1
	}
	_, _ = fmt.Fprintln(stdout, "healthy:", *url)
	return 0
}
