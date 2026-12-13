// Package mail sends transactional email (sign-in links, invites) over SMTP.
// Locally the server is Mailpit; in production any SMTP provider works.
package mail

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/tls"
	"errors"
	"fmt"
	"mime"
	"mime/quotedprintable"
	"net"
	"net/mail"
	"net/smtp"
	"net/url"
	"strings"
	"time"
)

// sendTimeout bounds one delivery when the context has no earlier deadline.
const sendTimeout = 30 * time.Second

// ErrInvalidMessage is returned for a message that cannot be sent safely.
var ErrInvalidMessage = errors.New("invalid message")

// Message is one plain-text email to a single recipient.
type Message struct {
	To      string
	Subject string
	Text    string
}

// SMTP delivers messages to one SMTP server.
type SMTP struct {
	from     *mail.Address
	addr     string // host:port
	host     string
	implicit bool // smtps: TLS from the first byte; smtp: STARTTLS when offered
	auth     smtp.Auth
}

// NewSMTP returns a sender for u (smtp://[user:pass@]host:port or
// smtps://user:pass@host:port) sending as from, e.g. "August <noreply@example.com>".
func NewSMTP(u *url.URL, from string) (*SMTP, error) {
	addr, err := mail.ParseAddress(from)
	if err != nil {
		return nil, fmt.Errorf("mail from %q: %w", from, err)
	}
	s := &SMTP{from: addr, addr: u.Host, host: u.Hostname(), implicit: u.Scheme == "smtps"}
	if u.Port() == "" {
		return nil, fmt.Errorf("smtp url needs a port, e.g. %s://%s:587", u.Scheme, u.Hostname())
	}
	if pass, ok := u.User.Password(); ok {
		// PlainAuth refuses to send credentials over an unencrypted remote connection.
		s.auth = smtp.PlainAuth("", u.User.Username(), pass, s.host)
	}
	return s, nil
}

// Send delivers m, honoring ctx's deadline (or sendTimeout).
func (s *SMTP) Send(ctx context.Context, m Message) error {
	raw, to, err := s.render(m, time.Now())
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, sendTimeout)
	defer cancel()

	conn, err := s.dial(ctx)
	if err != nil {
		return fmt.Errorf("smtp dial %s: %w", s.addr, err)
	}
	deadline, _ := ctx.Deadline()
	if err := conn.SetDeadline(deadline); err != nil {
		_ = conn.Close()
		return fmt.Errorf("smtp deadline: %w", err)
	}
	c, err := smtp.NewClient(conn, s.host)
	if err != nil {
		_ = conn.Close()
		return fmt.Errorf("smtp hello: %w", err)
	}
	defer func() { _ = c.Close() }()
	if err := s.deliver(c, to, raw); err != nil {
		return fmt.Errorf("smtp send to %s: %w", s.addr, err)
	}
	return nil
}

// dial opens the connection, with TLS from the start for smtps.
func (s *SMTP) dial(ctx context.Context) (net.Conn, error) {
	if s.implicit {
		d := &tls.Dialer{Config: &tls.Config{ServerName: s.host, MinVersion: tls.VersionTLS12}}
		return d.DialContext(ctx, "tcp", s.addr)
	}
	return new(net.Dialer).DialContext(ctx, "tcp", s.addr)
}

// deliver runs the SMTP conversation on an open client.
func (s *SMTP) deliver(c *smtp.Client, to string, raw []byte) error {
	if ok, _ := c.Extension("STARTTLS"); ok && !s.implicit {
		if err := c.StartTLS(&tls.Config{ServerName: s.host, MinVersion: tls.VersionTLS12}); err != nil {
			return fmt.Errorf("starttls: %w", err)
		}
	}
	if s.auth != nil {
		if err := c.Auth(s.auth); err != nil {
			return fmt.Errorf("auth: %w", err)
		}
	}
	if err := c.Mail(s.from.Address); err != nil {
		return fmt.Errorf("mail from: %w", err)
	}
	if err := c.Rcpt(to); err != nil {
		return fmt.Errorf("rcpt to: %w", err)
	}
	w, err := c.Data()
	if err != nil {
		return fmt.Errorf("data: %w", err)
	}
	if _, err := w.Write(raw); err != nil {
		return fmt.Errorf("write body: %w", err)
	}
	if err := w.Close(); err != nil {
		return fmt.Errorf("end body: %w", err)
	}
	if err := c.Quit(); err != nil {
		return fmt.Errorf("quit: %w", err)
	}
	return nil
}

// render builds the RFC 5322 message and returns it with the bare recipient
// address. The recipient must be a plain address and the subject a single
// line, so user input cannot inject headers.
func (s *SMTP) render(m Message, now time.Time) ([]byte, string, error) {
	to, err := mail.ParseAddress(m.To)
	if err != nil || to.Name != "" || to.Address != m.To {
		return nil, "", fmt.Errorf("%w: recipient must be a bare address", ErrInvalidMessage)
	}
	if strings.ContainsAny(m.Subject, "\r\n") {
		return nil, "", fmt.Errorf("%w: subject has a line break", ErrInvalidMessage)
	}
	domain := s.from.Address[strings.LastIndexByte(s.from.Address, '@')+1:]

	var b bytes.Buffer
	header := func(k, v string) { fmt.Fprintf(&b, "%s: %s\r\n", k, v) }
	header("From", s.from.String())
	header("To", to.Address)
	header("Subject", mime.QEncoding.Encode("utf-8", m.Subject))
	header("Date", now.UTC().Format(time.RFC1123Z))
	header("Message-ID", "<"+strings.ToLower(rand.Text())+"@"+domain+">")
	header("MIME-Version", "1.0")
	header("Content-Type", "text/plain; charset=utf-8")
	header("Content-Transfer-Encoding", "quoted-printable")
	b.WriteString("\r\n")
	qp := quotedprintable.NewWriter(&b)
	if _, err := qp.Write([]byte(strings.ReplaceAll(m.Text, "\n", "\r\n"))); err != nil {
		return nil, "", fmt.Errorf("encode body: %w", err)
	}
	if err := qp.Close(); err != nil {
		return nil, "", fmt.Errorf("encode body: %w", err)
	}
	return b.Bytes(), to.Address, nil
}
