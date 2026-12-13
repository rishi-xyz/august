package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/august-dev/august/backend/internal/telemetry"
	"github.com/august-dev/august/backend/internal/testutil"
)

func TestHealthz(t *testing.T) {
	t.Parallel()
	log, _ := testutil.NewLogger()
	h := NewHandler(&Server{}, log)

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
