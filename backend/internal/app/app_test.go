package app

import (
	"context"
	"encoding/base64"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/august-dev/august/backend/internal/config"
	"github.com/august-dev/august/backend/internal/testutil"
)

// testOptions runs on an ephemeral loopback ops port with a fresh database
// and logs into a buffer.
func testOptions(t *testing.T, env map[string]string) (Options, *testutil.LogBuffer) {
	t.Helper()
	logs := &testutil.LogBuffer{}
	base := map[string]string{
		"AUGUST_OPS_ADDR": "127.0.0.1:0", "AUGUST_DATABASE_URL": testutil.NewDatabase(t), "AUGUST_SMTP_URL": "smtp://127.0.0.1:1025", "AUGUST_S3_BUCKET": "artifacts",
		"AUGUST_SECRETS_KEY": base64.StdEncoding.EncodeToString(make([]byte, 32)),
	}
	for k, v := range env {
		base[k] = v
	}
	return Options{Service: "test", Getenv: func(k string) string { return base[k] }, Stdout: logs}, logs
}

func get(ctx context.Context, url string) (int, string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return 0, "", err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return 0, "", err
	}
	b, err := io.ReadAll(resp.Body)
	return resp.StatusCode, string(b), errors.Join(err, resp.Body.Close())
}

func TestRunServesOpsEndpoints(t *testing.T) {
	t.Parallel()
	opts, logs := testOptions(t, nil)
	err := Run(t.Context(), opts, func(ctx context.Context, d Deps) error {
		base := "http://" + d.OpsAddr.String()
		for path, want := range map[string]string{"/livez": "ok", "/readyz": `{"name":"postgres","status":"ok"}`, "/metrics": "go_goroutines"} {
			code, body, err := get(ctx, base+path)
			if err != nil || code != http.StatusOK || !strings.Contains(body, want) {
				t.Errorf("GET %s = %d %q (%v), want 200 containing %q", path, code, body, err, want)
			}
		}
		return nil // returning stops the ops server too
	})
	if err != nil {
		t.Fatalf("Run() = %v", err)
	}
	logs.Find(t, "starting")
	logs.Find(t, "stopped")
}

func TestRunStopsOnCancel(t *testing.T) {
	t.Parallel()
	opts, _ := testOptions(t, nil)
	ctx, cancel := context.WithCancel(t.Context())
	started, done := make(chan struct{}), make(chan error, 1)
	go func() {
		done <- Run(ctx, opts, func(ctx context.Context, _ Deps) error { close(started); <-ctx.Done(); return nil })
	}()
	<-started // cancel once running, as a SIGTERM would
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("Run() = %v, want nil after cancel", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("Run did not return after cancel")
	}
}

func TestRunErrors(t *testing.T) {
	t.Parallel()
	errBody := errors.New("body failed")
	tests := []struct {
		name    string
		env     map[string]string
		body    Body
		wantErr error // nil: any non-nil error
	}{
		{name: "body error is returned", body: func(context.Context, Deps) error { return errBody }, wantErr: errBody},
		{name: "invalid config", env: map[string]string{"AUGUST_ENV": "prod"}, wantErr: config.ErrInvalid},
		{name: "unreachable database", env: map[string]string{"AUGUST_DATABASE_URL": "postgres://u:p@127.0.0.1:1/x?connect_timeout=2"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			opts, _ := testOptions(t, tt.env)
			err := Run(t.Context(), opts, tt.body)
			if err == nil || tt.wantErr != nil && !errors.Is(err, tt.wantErr) {
				t.Fatalf("Run() = %v, want %v", err, tt.wantErr)
			}
		})
	}
}

func TestRunOpsListenError(t *testing.T) {
	t.Parallel()
	opts, _ := testOptions(t, map[string]string{"AUGUST_OPS_ADDR": "256.0.0.1:1"})
	err := Run(t.Context(), opts, func(context.Context, Deps) error { t.Error("body must not run"); return nil })
	if err == nil || !strings.Contains(err.Error(), "listen ops") {
		t.Fatalf("Run() = %v, want a listen ops error", err)
	}
}
