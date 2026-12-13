// Command api is the August control-plane HTTP server.
package main

import (
	"context"
	"fmt"
	"net"
	"os"

	"github.com/august-dev/august/backend/internal/api"
	"github.com/august-dev/august/backend/internal/app"
	"github.com/august-dev/august/backend/internal/auth"
	"github.com/august-dev/august/backend/internal/httpx"
	"github.com/august-dev/august/backend/internal/mail"
	"github.com/august-dev/august/backend/internal/org"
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
	authSvc := auth.New(auth.Options{
		Store: d.Store, Mailer: mailer, Log: d.Log, PublicURL: d.Config.PublicURL, GitHub: d.Config.GitHubOAuth,
	})
	h, err := api.NewHandler(&api.Server{Auth: authSvc, Orgs: org.New(d.Store), Store: d.Store, Log: d.Log}, d.Config.PublicURL)
	if err != nil {
		return err
	}
	ln, err := new(net.ListenConfig).Listen(ctx, "tcp", d.Config.HTTPAddr)
	if err != nil {
		return fmt.Errorf("listen %s: %w", d.Config.HTTPAddr, err)
	}
	h = httpx.Wrap(h, httpx.Options{Log: d.Log, Telemetry: d.Telemetry, Operation: "api", OnPanic: api.InternalError})
	return httpx.Serve(ctx, httpx.NewServer(d.Config.HTTPAddr, h), ln, d.Log)
}
