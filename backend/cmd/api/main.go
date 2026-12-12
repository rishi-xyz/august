// Command api is the August control-plane HTTP server.
package main

import (
	"context"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"

	"github.com/august-dev/august/backend/internal/config"
	"github.com/august-dev/august/backend/internal/httpx"
	"github.com/august-dev/august/backend/internal/telemetry"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "api:", err)
		os.Exit(1)
	}
}

// run wires configuration, logging and routes, then serves until SIGINT/SIGTERM.
func run() error {
	cfg, err := config.Load(os.Getenv)
	if err != nil {
		return err
	}
	log := telemetry.NewLogger(os.Stdout, cfg.LogLevel, "api")

	mux := http.NewServeMux()
	mux.Handle("GET /healthz", httpx.Health())

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	ln, err := new(net.ListenConfig).Listen(ctx, "tcp", cfg.HTTPAddr)
	if err != nil {
		return fmt.Errorf("listen %s: %w", cfg.HTTPAddr, err)
	}
	log.Info("api starting", slog.String("env", string(cfg.Env)))
	return httpx.Serve(ctx, httpx.NewServer(cfg.HTTPAddr, mux), ln, log)
}
