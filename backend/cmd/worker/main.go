// Command worker runs August's background jobs (River) until stopped.
// Job handlers arrive in checklist task 2.6; for now it only starts and stops cleanly.
package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/august-dev/august/backend/internal/config"
	"github.com/august-dev/august/backend/internal/telemetry"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "worker:", err)
		os.Exit(1)
	}
}

// run loads configuration and blocks until SIGINT/SIGTERM.
func run() error {
	cfg, err := config.Load(os.Getenv)
	if err != nil {
		return err
	}
	log := telemetry.NewLogger(os.Stdout, cfg.LogLevel, "worker")

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	log.Info("worker started", slog.String("env", string(cfg.Env)))
	<-ctx.Done()
	log.Info("worker stopped")
	return nil
}
