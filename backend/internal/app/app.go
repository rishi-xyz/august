// Package app is the process bootstrap shared by every control-plane binary
// (api, worker): configuration, logging, telemetry, the internal ops server
// and graceful shutdown live here once, not in each main.
package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"os"
	"os/signal"
	"syscall"
	"time"

	"golang.org/x/sync/errgroup"

	"github.com/august-dev/august/backend/internal/config"
	"github.com/august-dev/august/backend/internal/httpx"
	"github.com/august-dev/august/backend/internal/ops"
	"github.com/august-dev/august/backend/internal/store"
	"github.com/august-dev/august/backend/internal/telemetry"
)

// telemetryFlushTimeout bounds the final span flush at exit.
const telemetryFlushTimeout = 5 * time.Second

// Options identify the binary and its process environment.
type Options struct {
	// Service names the binary in logs, traces and metrics, e.g. "api".
	Service string
	// Getenv reads configuration (normally os.Getenv).
	Getenv func(string) string
	// Stdout receives the JSON log.
	Stdout io.Writer
}

// Deps are the process-wide dependencies handed to a binary's main loop.
type Deps struct {
	Config    config.Config
	Log       *slog.Logger
	Telemetry *telemetry.Telemetry
	// Store is the database; it is checked by /readyz.
	Store *store.Store
	// OpsAddr is the ops server's bound address (useful when configured with port 0).
	OpsAddr net.Addr
}

// Body is a binary's main loop. It runs until ctx is canceled and returns nil
// after a clean stop.
type Body func(ctx context.Context, deps Deps) error

// Main runs body as service with the real process environment, stopping on
// SIGINT or SIGTERM, and returns the process exit code.
func Main(service string, body Body) int {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := Run(ctx, Options{Service: service, Getenv: os.Getenv, Stdout: os.Stdout}, body); err != nil {
		fmt.Fprintf(os.Stderr, "%s: %v\n", service, err)
		return 1
	}
	return 0
}

// Run loads configuration, sets up logging and telemetry, opens the database,
// serves the ops endpoints and runs body. It returns when ctx is canceled or when body or the
// ops server stops, after shutting everything down.
func Run(ctx context.Context, opts Options, body Body) (err error) {
	cfg, err := config.Load(opts.Getenv)
	if err != nil {
		return fmt.Errorf("config: %w", err)
	}
	log := telemetry.NewLogger(opts.Stdout, cfg.LogLevel, opts.Service)

	tel, err := telemetry.Setup(ctx, telemetry.Options{
		Service: opts.Service, Environment: string(cfg.Env), OTLPEndpoint: cfg.OTLPEndpoint,
	})
	if err != nil {
		return err
	}
	defer func() {
		flushCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), telemetryFlushTimeout)
		defer cancel()
		err = errors.Join(err, tel.Shutdown(flushCtx))
	}()

	db, err := store.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer db.Close()

	ln, err := new(net.ListenConfig).Listen(ctx, "tcp", cfg.OpsAddr)
	if err != nil {
		return fmt.Errorf("listen ops %s: %w", cfg.OpsAddr, err)
	}
	opsLog := log.With(slog.String("server", "ops"))
	checks := []ops.Check{{Name: "postgres", Probe: db.Ping}}
	opsSrv := httpx.NewServer(cfg.OpsAddr, ops.NewHandler(checks, tel.Metrics))

	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	deps := Deps{Config: cfg, Log: log, Telemetry: tel, Store: db, OpsAddr: ln.Addr()}

	log.InfoContext(ctx, "starting", slog.String("env", string(cfg.Env)), slog.String("version", telemetry.Version()))
	var g errgroup.Group
	g.Go(func() error { defer cancel(); return httpx.Serve(ctx, opsSrv, ln, opsLog) })
	g.Go(func() error { defer cancel(); return body(ctx, deps) })
	err = g.Wait()
	log.InfoContext(ctx, "stopped")
	return err
}
