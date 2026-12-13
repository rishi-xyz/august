package testutil

import (
	"context"
	"regexp"
	"sync"
	"testing"

	"github.com/august-dev/august/backend/internal/mail"
)

// Mailbox is an in-memory auth.Mailer that records every message sent.
type Mailbox struct {
	mu   sync.Mutex
	msgs []mail.Message
}

// Send records m.
func (b *Mailbox) Send(_ context.Context, m mail.Message) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.msgs = append(b.msgs, m)
	return nil
}

// Messages returns a copy of everything sent so far.
func (b *Mailbox) Messages() []mail.Message {
	b.mu.Lock()
	defer b.mu.Unlock()
	return append([]mail.Message(nil), b.msgs...)
}

// magicTokenRe finds the token in a sign-in link's URL fragment.
var magicTokenRe = regexp.MustCompile(`#token=([A-Za-z0-9_-]+)`)

// MagicLinkToken returns the token from the last sign-in email sent to addr.
func (b *Mailbox) MagicLinkToken(t testing.TB, addr string) string {
	t.Helper()
	msgs := b.Messages()
	for i := len(msgs) - 1; i >= 0; i-- {
		if msgs[i].To == addr {
			if m := magicTokenRe.FindStringSubmatch(msgs[i].Text); m != nil {
				return m[1]
			}
		}
	}
	t.Fatalf("no sign-in link sent to %s in %d messages", addr, len(msgs))
	return ""
}
