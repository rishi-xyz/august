package mail

import (
	"errors"
	"net/url"
	"testing"
	"time"
)

func newTestSMTP(t *testing.T, u string) *SMTP {
	t.Helper()
	parsed, err := url.Parse(u)
	if err != nil {
		t.Fatal(err)
	}
	s, err := NewSMTP(parsed, "August <noreply@august.test>")
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestRenderRejectsInjection(t *testing.T) {
	t.Parallel()
	s := newTestSMTP(t, "smtp://127.0.0.1:1025")
	for name, m := range map[string]Message{
		"display name":      {To: "Eve <eve@example.com>", Subject: "s"},
		"header in address": {To: "a@example.com\r\nBcc: eve@example.com", Subject: "s"},
		"header in subject": {To: "a@example.com", Subject: "hi\r\nBcc: eve@example.com"},
		"two recipients":    {To: "a@example.com, b@example.com", Subject: "s"},
		"not an address":    {To: "nobody", Subject: "s"},
	} {
		if _, _, err := s.render(m, time.Now()); !errors.Is(err, ErrInvalidMessage) {
			t.Errorf("%s: err = %v, want ErrInvalidMessage", name, err)
		}
	}
}

func TestNewSMTPValidates(t *testing.T) {
	t.Parallel()
	u, _ := url.Parse("smtp://mail.example.com")
	if _, err := NewSMTP(u, "August <noreply@example.com>"); err == nil {
		t.Error("a URL without a port was accepted")
	}
	u, _ = url.Parse("smtp://mail.example.com:25")
	if _, err := NewSMTP(u, "not an address"); err == nil {
		t.Error("a bad From was accepted")
	}
}
