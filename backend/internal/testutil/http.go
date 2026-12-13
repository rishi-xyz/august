package testutil

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

// ServeAndCheck sends method path to h and fails the test unless the response
// has wantCode and, when wantBody is not empty, exactly wantBody.
func ServeAndCheck(t testing.TB, h http.Handler, method, path string, wantCode int, wantBody string) {
	t.Helper()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(method, path, nil))
	if rec.Code != wantCode {
		t.Fatalf("%s %s: status = %d, want %d", method, path, rec.Code, wantCode)
	}
	if wantBody != "" && rec.Body.String() != wantBody {
		t.Errorf("%s %s: body = %q, want %q", method, path, rec.Body.String(), wantBody)
	}
}
