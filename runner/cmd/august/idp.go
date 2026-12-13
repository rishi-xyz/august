package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"time"

	"github.com/august-dev/august/runner/idp"
)

// runIDP serves the mock OpenID Connect provider until SIGTERM. The test
// users come from AUGUST_IDP_USERS, a JSON list of {email, role}.
func runIDP(args []string, stderr io.Writer) int {
	fs := flag.NewFlagSet("idp", flag.ContinueOnError)
	fs.SetOutput(stderr)
	listen := fs.String("listen", ":9400", "address to listen on")
	cfg := idp.Config{}
	fs.StringVar(&cfg.Issuer, "issuer", "", "the URL apps and browsers reach the provider at (required)")
	fs.StringVar(&cfg.ClientID, "client-id", "", "the app's client id (required)")
	fs.StringVar(&cfg.ClientSecret, "client-secret", "", "the app's client secret (required)")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if err := json.Unmarshal([]byte(os.Getenv("AUGUST_IDP_USERS")), &cfg.Users); err != nil {
		_, _ = fmt.Fprintln(stderr, "august idp: AUGUST_IDP_USERS must be a JSON list of {\"email\", \"role\"}:", err)
		return 2
	}
	p, err := idp.New(cfg)
	if err != nil {
		_, _ = fmt.Fprintln(stderr, "august idp:", err)
		return 2
	}
	log := slog.New(slog.NewJSONHandler(stderr, nil))
	srv := &http.Server{Addr: *listen, Handler: p, ReadHeaderTimeout: 10 * time.Second}
	log.Info("mock identity provider listening", "addr", *listen, "issuer", cfg.Issuer, "users", len(cfg.Users))
	return serve(srv, log, "mock identity provider")
}
