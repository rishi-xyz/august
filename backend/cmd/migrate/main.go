// Command migrate applies pending database migrations and exits. It runs as a
// pre-deploy job (.docs/07-ops/deployment.md) and locally via `make migrate`;
// api and worker never migrate, they only refuse to start on an older schema.
package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/august-dev/august/backend/internal/config"
	"github.com/august-dev/august/backend/internal/store"
	"github.com/august-dev/august/backend/internal/telemetry"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "migrate:", err)
		os.Exit(1)
	}
}

// run loads configuration and migrates the configured database.
func run() error {
	cfg, err := config.Load(os.Getenv)
	if err != nil {
		return fmt.Errorf("config: %w", err)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	log := telemetry.NewLogger(os.Stdout, cfg.LogLevel, "migrate")
	if err := store.Migrate(ctx, cfg.DatabaseURL, log); err != nil {
		return err
	}
	log.InfoContext(ctx, "database is up to date")
	return nil
}
