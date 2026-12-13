package auth

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/mail"
	"strings"

	augmail "github.com/august-dev/august/backend/internal/mail"
	"github.com/august-dev/august/backend/internal/store"
)

// maxEmailLen is the longest address SMTP allows (RFC 5321).
const maxEmailLen = 254

// magicLinkText is the body of the sign-in email; %s is the link.
const magicLinkText = `Sign in to August

Open this link to sign in. It works once and expires in 15 minutes:

%s

If you did not ask to sign in, you can ignore this email.
`

// RequestMagicLink emails a one-time sign-in link to email. It does not reveal
// whether an account exists: the user is created on first sign-in instead.
func (s *Service) RequestMagicLink(ctx context.Context, email string) error {
	email, err := normalizeEmail(email)
	if err != nil {
		return err
	}
	recent, err := s.store.CountRecentLoginTokens(ctx, store.CountRecentLoginTokensParams{
		Email: email, WindowSeconds: loginRateWindow.Seconds(),
	})
	if err != nil {
		return fmt.Errorf("count login tokens: %w", err)
	}
	if recent >= loginRateMax {
		return ErrRateLimited
	}

	token, hash := newToken()
	err = s.store.CreateLoginToken(ctx, store.CreateLoginTokenParams{
		TokenHash: hash, Email: email, TtlSeconds: LoginTokenTTL.Seconds(),
	})
	if err != nil {
		return fmt.Errorf("create login token: %w", err)
	}
	// The token travels in the URL fragment, which browsers never send to a
	// server, so it stays out of access logs and Referer headers.
	link := s.DashboardURL("/auth/verify") + "#token=" + token
	err = s.mailer.Send(ctx, augmail.Message{To: email, Subject: "Your August sign-in link", Text: fmt.Sprintf(magicLinkText, link)})
	if err != nil {
		return fmt.Errorf("send sign-in email: %w", err)
	}
	return nil
}

// VerifyMagicLink consumes a magic-link token (single use) and starts a
// session for its email, creating the user on first sign-in.
func (s *Service) VerifyMagicLink(ctx context.Context, token string, c Client) (*http.Cookie, error) {
	if token == "" {
		return nil, ErrUnauthenticated
	}
	email, err := s.store.ConsumeLoginToken(ctx, hashToken(token))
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

// normalizeEmail accepts a bare address ("a@b.c", no display name) of at most
// maxEmailLen bytes, trimmed of surrounding space.
func normalizeEmail(email string) (string, error) {
	email = strings.TrimSpace(email)
	addr, err := mail.ParseAddress(email)
	if err != nil || addr.Name != "" || addr.Address != email || len(email) > maxEmailLen {
		return "", ErrInvalidEmail
	}
	return email, nil
}
