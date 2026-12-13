package auth

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/mail"
	"strings"

	"github.com/riverqueue/river"

	"github.com/august-dev/august/backend/internal/jobs"
	augmail "github.com/august-dev/august/backend/internal/mail"
	"github.com/august-dev/august/backend/internal/ratelimit"
	"github.com/august-dev/august/backend/internal/store"
	"github.com/august-dev/august/backend/internal/token"
)

// maxEmailLen is the longest address SMTP allows (RFC 5321).
const maxEmailLen = 254

// magicLinkText is the body of the sign-in email; %s is the link.
const magicLinkText = `Sign in to August

Open this link to sign in. It works once and expires in 15 minutes:

%s

If you did not ask to sign in, you can ignore this email.
`

// RequestMagicLink queues a one-time sign-in link for email (MagicLinkWorker
// sends it). It does not reveal whether an account exists: the user is
// created on first sign-in instead. Over the per-address limit the error
// wraps ErrRateLimited and a *ratelimit.LimitError.
func (s *Service) RequestMagicLink(ctx context.Context, email string) error {
	email, err := NormalizeEmail(email)
	if err != nil {
		return err
	}
	// Addresses are case-insensitive (citext), so one count per spelling would let case variants through.
	if err := s.emails.Allow(ctx, strings.ToLower(email)); err != nil {
		if errors.Is(err, ratelimit.ErrLimited) {
			return fmt.Errorf("%w: %w", ErrRateLimited, err)
		}
		return err
	}
	return s.store.WithTx(ctx, func(tx *store.Tx) error {
		return s.jobs.Enqueue(ctx, tx, jobs.SendMagicLink{Email: email})
	})
}

// SendMagicLink creates a sign-in token for email and emails its link. The
// token row commits only if the email was handed to the mail server; a retry
// makes a fresh token.
func (s *Service) SendMagicLink(ctx context.Context, email string) error {
	if s.mailer == nil {
		return errors.New("auth: no mailer configured")
	}
	return s.store.WithTx(ctx, func(tx *store.Tx) error {
		raw, hash := token.New()
		err := tx.CreateLoginToken(ctx, store.CreateLoginTokenParams{
			TokenHash: hash, Email: email, TtlSeconds: LoginTokenTTL.Seconds(),
		})
		if err != nil {
			return fmt.Errorf("create login token: %w", err)
		}
		// The token travels in the URL fragment, which browsers never send to a
		// server, so it stays out of access logs and Referer headers.
		link := s.DashboardURL("/auth/verify") + "#token=" + raw
		err = s.mailer.Send(ctx, augmail.Message{To: email, Subject: "Your August sign-in link", Text: fmt.Sprintf(magicLinkText, link)})
		if err != nil {
			return fmt.Errorf("send sign-in email: %w", err)
		}
		return nil
	})
}

// MagicLinkWorker works jobs.SendMagicLink.
type MagicLinkWorker struct {
	river.WorkerDefaults[jobs.SendMagicLink]
	Service *Service
}

// Work sends one sign-in email.
func (w *MagicLinkWorker) Work(ctx context.Context, job *river.Job[jobs.SendMagicLink]) error {
	return w.Service.SendMagicLink(ctx, job.Args.Email)
}

// VerifyMagicLink consumes a magic-link token (single use) and starts a
// session for its email, creating the user on first sign-in.
func (s *Service) VerifyMagicLink(ctx context.Context, raw string, c Client) (*http.Cookie, error) {
	if raw == "" {
		return nil, ErrUnauthenticated
	}
	email, err := s.store.ConsumeLoginToken(ctx, token.Hash(raw))
	if errors.Is(err, store.ErrNotFound) {
		return nil, ErrUnauthenticated // unknown, used or expired: one answer for all
	}
	if err != nil {
		return nil, fmt.Errorf("consume login token: %w", err)
	}
	user, err := s.store.UpsertUserByEmail(ctx, email)
	if err != nil {
		return nil, fmt.Errorf("upsert user: %w", err)
	}
	return s.startSession(ctx, user.ID, c)
}

// NormalizeEmail accepts a bare address ("a@b.c", no display name) of at most
// maxEmailLen bytes, trimmed of surrounding space.
func NormalizeEmail(email string) (string, error) {
	email = strings.TrimSpace(email)
	addr, err := mail.ParseAddress(email)
	if err != nil || addr.Name != "" || addr.Address != email || len(email) > maxEmailLen {
		return "", ErrInvalidEmail
	}
	return email, nil
}
