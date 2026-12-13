// Command api is the August control-plane HTTP server.
package main

import (
	"context"
	"fmt"
	"net"
	"os"

	"github.com/august-dev/august/backend/internal/api"
	"github.com/august-dev/august/backend/internal/app"
	"github.com/august-dev/august/backend/internal/blob"
	"github.com/august-dev/august/backend/internal/httpx"
	"github.com/august-dev/august/backend/internal/mail"
)

func main() {
	os.Exit(app.Main("api", serve))
}

// serve runs the public API on the configured address until ctx is canceled.
func serve(ctx context.Context, d app.Deps) error {
	mailer, err := mail.NewSMTP(d.Config.SMTPURL, d.Config.MailFrom)
	if err != nil {
		return err
	}
	h, err := api.New(api.Options{
		Store: d.Store, Log: d.Log, Mailer: mailer, PublicURL: d.Config.PublicURL, GitHub: d.Config.GitHub, S3: d.Config.S3,
	})
	if err != nil {
		return err
	}
	// Storage only backs artifacts, so the API serves without it; say so loudly.
	if err := blob.New(d.Config.S3).Ping(ctx); err != nil {
		d.Log.WarnContext(ctx, "artifact storage unreachable; artifact downloads will fail", "err", err)
	}
	ln, err := new(net.ListenConfig).Listen(ctx, "tcp", d.Config.HTTPAddr)
	if err != nil {
		return fmt.Errorf("listen %s: %w", d.Config.HTTPAddr, err)
	}
	h = httpx.Wrap(h, httpx.Options{Log: d.Log, Telemetry: d.Telemetry, Operation: "api", OnPanic: api.InternalError})
	return httpx.Serve(ctx, httpx.NewServer(d.Config.HTTPAddr, h), ln, d.Log)
}
