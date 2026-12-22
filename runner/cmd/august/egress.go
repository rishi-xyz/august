package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/august-dev/august/runner/egress"
)

// runEgress serves the sandbox's egress proxy until SIGTERM.
func runEgress(args []string, stderr io.Writer) int {
	fs := flag.NewFlagSet("egress", flag.ContinueOnError)
	fs.SetOutput(stderr)
	listen := fs.String("listen", ":3128", "address to listen on")
	allow := fs.String("allow", "", "comma-separated hosts to allow (api.example.com, *.example.com)")
	devHost := fs.String("dev-allow", "", "local development only: one host:port to dial although it is private")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	var hosts []string
	if *allow != "" {
		hosts = strings.Split(*allow, ",")
	}
	policy, err := egress.NewPolicy(hosts)
	if err != nil {
		_, _ = fmt.Fprintln(stderr, "august egress:", err)
		return 2
	}
	if *devHost != "" {
		if err := egress.CheckDevHost(*devHost); err != nil {
			_, _ = fmt.Fprintln(stderr, "august egress:", err)
			return 2
		}
	}
	log := slog.New(slog.NewJSONHandler(stderr, nil))
	srv := &http.Server{
		Addr: *listen, Handler: &egress.Proxy{Policy: policy, Log: log, DevHost: *devHost},
		ReadHeaderTimeout: 10 * time.Second,
	}
	log.Info("egress proxy listening", "addr", *listen, "allow", hosts, "dev_allow", *devHost)
	return serve(srv, log, "egress proxy")
}

// serve runs srv until SIGTERM or SIGINT, then shuts it down gracefully;
// the result is the exit code.
func serve(srv *http.Server, log *slog.Logger, what string) int {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer stop()
	go func() {
		<-ctx.Done()
		shutdown, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutdown)
	}()
	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Error(what, "error", err.Error())
		return 1
	}
	return 0
}
