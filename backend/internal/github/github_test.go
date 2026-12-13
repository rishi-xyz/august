package github_test

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/august-dev/august/backend/internal/github"
	"github.com/august-dev/august/backend/internal/testutil"
)

func TestValidSignature(t *testing.T) {
	t.Parallel()
	body := []byte(`{"zen":"hi"}`)
	good := testutil.SignWebhook(body)
	secret := []byte(testutil.FakeWebhookSecret)
	tests := []struct {
		name   string
		secret []byte
		body   []byte
		header string
		want   bool
	}{
		{"valid", secret, body, good, true},
		{"other secret", []byte("nope"), body, good, false},
		{"other body", secret, []byte(`{}`), good, false},
		{"no prefix", secret, body, good[len("sha256="):], false},
		{"sha1 header", secret, body, "sha1=" + good[len("sha256="):], false},
		{"not hex", secret, body, "sha256=zz", false},
		{"empty", secret, body, "", false},
		{"no secret configured", nil, body, good, false},
	}
	for _, tt := range tests {
		if got := github.ValidSignature(tt.secret, tt.body, tt.header); got != tt.want {
			t.Errorf("%s: ValidSignature = %v, want %v", tt.name, got, tt.want)
		}
	}
}

func TestState(t *testing.T) {
	t.Parallel()
	type data struct{ Org string }
	state, cookie, err := github.NewState(data{Org: "acme"})
	if err != nil {
		t.Fatal(err)
	}
	var got data
	if err := github.CheckState(cookie, state, &got); err != nil || got.Org != "acme" {
		t.Fatalf("CheckState = %+v, %v", got, err)
	}
	other, _, _ := github.NewState(data{})
	for name, c := range map[string][2]string{
		"wrong state":    {cookie, other},
		"empty state":    {cookie, ""},
		"no cookie":      {"", state},
		"garbage cookie": {"!!", state},
	} {
		if err := github.CheckState(c[0], c[1], &got); !errors.Is(err, github.ErrState) {
			t.Errorf("%s: err = %v, want ErrState", name, err)
		}
	}
}

func TestFromFork(t *testing.T) {
	t.Parallel()
	for raw, want := range map[string]bool{
		`{"repository":{"id":1},"pull_request":{"head":{"repo":{"id":1}}}}`: false,
		`{"repository":{"id":1},"pull_request":{"head":{"repo":{"id":2}}}}`: true,
		`{"repository":{"id":1},"pull_request":{"head":{"repo":null}}}`:     true, // fork deleted
	} {
		var e github.PullRequestEvent
		if err := json.Unmarshal([]byte(raw), &e); err != nil {
			t.Fatal(err)
		}
		if e.FromFork() != want {
			t.Errorf("%s: FromFork = %v, want %v", raw, !want, want)
		}
	}
}

func TestAPIErrors(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-GitHub-Api-Version") != github.APIVersion {
			http.Error(w, "no version", http.StatusBadRequest)
			return
		}
		http.NotFound(w, r)
	}))
	t.Cleanup(srv.Close)
	u, _ := url.Parse(srv.URL)
	_, err := github.NewClient(u, nil).User(t.Context(), "tok")
	var apiErr *github.APIError
	if !errors.Is(err, github.ErrNotFound) || !errors.As(err, &apiErr) || apiErr.Path != "/user" {
		t.Errorf("err = %v, want a 404 APIError for /user", err)
	}
}
