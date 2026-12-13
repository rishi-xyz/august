package testutil

import (
	"encoding/json"
	"net/http"
	"net/url"
	"testing"

	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/wait"
)

// Mailpit is a running Mailpit container (the image pinned in deploy/compose).
type Mailpit struct {
	// SMTPURL accepts mail, e.g. smtp://127.0.0.1:49153.
	SMTPURL *url.URL
	api     string
}

// NewMailpit starts Mailpit for one test; it is removed when the test ends.
func NewMailpit(t testing.TB) *Mailpit {
	t.Helper()
	img, err := composeImage("mailpit")
	if err != nil {
		t.Fatal(err)
	}
	ctx := t.Context()
	c, err := testcontainers.Run(ctx, img,
		testcontainers.WithExposedPorts("1025/tcp", "8025/tcp"),
		testcontainers.WithWaitStrategy(wait.ForHTTP("/readyz").WithPort("8025/tcp")),
	)
	testcontainers.CleanupContainer(t, c)
	if err != nil {
		t.Fatalf("start %s: %v", img, err)
	}
	endpoint := func(port string) string {
		e, err := c.PortEndpoint(ctx, port, "")
		if err != nil {
			t.Fatal(err)
		}
		return e
	}
	return &Mailpit{SMTPURL: &url.URL{Scheme: "smtp", Host: endpoint("1025/tcp")}, api: "http://" + endpoint("8025/tcp")}
}

// MailpitMessage is one received message as Mailpit's API reports it.
type MailpitMessage struct {
	From    struct{ Address, Name string }
	To      []struct{ Address string }
	Subject string
	Text    string
	Headers map[string][]string
}

// Latest returns the most recently received message, with its text and headers.
func (m *Mailpit) Latest(t testing.TB) MailpitMessage {
	t.Helper()
	var msg MailpitMessage
	m.get(t, "/api/v1/message/latest", &msg)
	m.get(t, "/api/v1/message/latest/headers", &msg.Headers)
	return msg
}

func (m *Mailpit) get(t testing.TB, path string, out any) {
	t.Helper()
	code, body, _ := Fetch(t, m.api+path)
	if code != http.StatusOK {
		t.Fatalf("mailpit GET %s: %d", path, code)
	}
	if err := json.Unmarshal([]byte(body), out); err != nil {
		t.Fatal(err)
	}
}
