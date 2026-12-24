package main

import (
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"time"

	"github.com/shopspring/decimal"

	"github.com/august-dev/august/runner/llm"
)

// runGateway serves a self-hosted run's LLM gateway until SIGTERM: the
// agent's model calls, checked and budgeted, forwarded with the customer's
// key (runner/llm.Gateway).
func runGateway(args []string, stderr io.Writer) int {
	fs := flag.NewFlagSet("gateway", flag.ContinueOnError)
	fs.SetOutput(stderr)
	listen := fs.String("listen", ":8080", "address to listen on")
	budget := fs.String("budget", llm.DefaultRunBudgetUSD, "most the run may spend on model calls, in USD")
	if err := fs.Parse(args); err != nil {
		return exitUsage
	}
	usd, err := decimal.NewFromString(*budget)
	token := os.Getenv(llm.GatewayTokenEnv)
	provider, perr := llm.FromEnv(os.Getenv)
	switch {
	case err != nil || !usd.IsPositive():
		_, _ = fmt.Fprintln(stderr, "august gateway: -budget must be a positive amount, e.g. 5 or 2.50")
		return exitUsage
	case perr != nil:
		_, _ = fmt.Fprintln(stderr, "august gateway:", perr)
		return exitUsage
	case provider == nil || token == "":
		_, _ = fmt.Fprintf(stderr, "august gateway: %s and %s are required\n", llm.EnvKey, llm.GatewayTokenEnv)
		return exitUsage
	}
	log := slog.New(slog.NewJSONHandler(stderr, nil))
	g := llm.NewGateway(llm.NewClient(provider), token, usd, log)
	srv := &http.Server{Addr: *listen, Handler: g.Handler(), ReadHeaderTimeout: 10 * time.Second}
	log.Info("LLM gateway listening", "addr", *listen, "provider", provider.Name, "budget_usd", usd.String())
	code := serve(srv, log, "LLM gateway")
	log.Info("LLM gateway stopped", "spent_usd", g.Spent().StringFixed(4))
	return code
}
