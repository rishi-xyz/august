package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/august-dev/august/backend/internal/telemetry"
	"github.com/august-dev/august/backend/internal/testutil"
)

func TestHealthz(t *testing.T) {
	t.Parallel()
	h := newTestAPI(t, nil).h

	tests := []struct {
		method   string
		wantCode int
		wantBody string
	}{
		{method: http.MethodGet, wantCode: http.StatusOK, wantBody: "{\"status\":\"ok\"}\n"},
		{method: http.MethodPost, wantCode: http.StatusMethodNotAllowed},
	}
	for _, tt := range tests {
		t.Run(tt.method, func(t *testing.T) {
			t.Parallel()
			testutil.ServeAndCheck(t, h, tt.method, "/healthz", tt.wantCode, tt.wantBody)
		})
	}
}

func TestWriteProblem(t *testing.T) {
	t.Parallel()
	ptr := func(s string) *string { return &s }

	tests := []struct {
		name      string
		write     func(http.ResponseWriter, *http.Request)
		requestID string
		want      Problem
	}{
		{
			name:      "detail and request id",
			write:     func(w http.ResponseWriter, r *http.Request) { WriteProblem(w, r, http.StatusBadRequest, "bad cursor") },
			requestID: "req-1",
			want:      Problem{Type: "about:blank", Title: "Bad Request", Status: 400, Detail: ptr("bad cursor"), RequestId: ptr("req-1")},
		},
		{
			name:  "internal error hides detail",
			write: InternalError,
			want:  Problem{Type: "about:blank", Title: "Internal Server Error", Status: 500},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			r := httptest.NewRequest(http.MethodGet, "/", nil)
			if tt.requestID != "" {
				r = r.WithContext(telemetry.WithRequestID(r.Context(), tt.requestID))
			}
			rec := httptest.NewRecorder()
			tt.write(rec, r)

			if rec.Code != tt.want.Status {
				t.Errorf("status = %d, want %d", rec.Code, tt.want.Status)
			}
			if ct := rec.Header().Get("Content-Type"); ct != "application/problem+json" {
				t.Errorf("Content-Type = %q", ct)
			}
			var got Problem
			if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
				t.Fatal(err)
			}
			gotJSON, _ := json.Marshal(got)
			wantJSON, _ := json.Marshal(tt.want)
			if string(gotJSON) != string(wantJSON) {
				t.Errorf("problem = %s, want %s", gotJSON, wantJSON)
			}
		})
	}
}

// TestAuthOperationsDeclare429 keeps the spec in step with the guard, which
// rate-limits every operation under /v1/auth/.
func TestAuthOperationsDeclare429(t *testing.T) {
	t.Parallel()
	spec, err := GetSwagger()
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for path, item := range spec.Paths.Map() {
		if !strings.HasPrefix(path, authPathPrefix) {
			continue
		}
		for method, op := range item.Operations() {
			n++
			if r := op.Responses.Value("429"); r == nil || r.Ref != "#/components/responses/RateLimited" {
				t.Errorf("%s %s does not declare 429 RateLimited", method, path)
			}
		}
	}
	if n == 0 {
		t.Fatal("no operations under " + authPathPrefix)
	}
}
