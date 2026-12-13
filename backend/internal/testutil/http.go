package testutil

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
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

// PutPresigned uploads body to a presigned URL with the signed headers, as a
// runner does, and returns the response status.
func PutPresigned(t testing.TB, url string, h http.Header, body string) int {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), http.MethodPut, url, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	req.Header = h.Clone()
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode >= 500 {
		b, _ := io.ReadAll(resp.Body)
		t.Logf("PUT %s: %d %s", req.URL.Path, resp.StatusCode, b)
	}
	return resp.StatusCode
}

// Fetch GETs url and returns the status, body and headers.
func Fetch(t testing.TB, url string) (int, string, http.Header) {
	t.Helper()
	// Not canceled with the test, so cleanups can fetch too.
	req, err := http.NewRequestWithContext(context.WithoutCancel(t.Context()), http.MethodGet, url, nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	return resp.StatusCode, string(b), resp.Header
}
