package mail_test

import (
	"net/url"
	"strings"
	"testing"

	"github.com/august-dev/august/backend/internal/mail"
	"github.com/august-dev/august/backend/internal/testutil"
)

func TestSendDeliversToMailpit(t *testing.T) {
	t.Parallel()
	mp := testutil.NewMailpit(t)
	s, err := mail.NewSMTP(mp.SMTPURL, "August <noreply@august.test>")
	if err != nil {
		t.Fatal(err)
	}
	text := "Héllo — click https://app.example.com/auth/verify#token=abc_DEF-123\nbye"
	if err := s.Send(t.Context(), mail.Message{To: "dev@example.com", Subject: "Sign in — August", Text: text}); err != nil {
		t.Fatal(err)
	}

	got := mp.Latest(t)
	if got.Subject != "Sign in — August" || got.From.Address != "noreply@august.test" || got.From.Name != "August" ||
		len(got.To) != 1 || got.To[0].Address != "dev@example.com" {
		t.Errorf("message = %+v", got)
	}
	if strings.TrimSpace(strings.ReplaceAll(got.Text, "\r\n", "\n")) != text {
		t.Errorf("text = %q, want %q", got.Text, text)
	}
	if id := got.Headers["Message-Id"]; len(id) != 1 || !strings.HasSuffix(id[0], "@august.test>") {
		t.Errorf("Message-ID = %v", id)
	}
}

func TestSendFailsFast(t *testing.T) {
	t.Parallel()
	u, _ := url.Parse("smtp://127.0.0.1:1") // nothing listens on port 1
	s, err := mail.NewSMTP(u, "August <noreply@august.test>")
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Send(t.Context(), mail.Message{To: "a@example.com", Subject: "s", Text: "t"}); err == nil {
		t.Error("Send to a closed port succeeded")
	}
}
