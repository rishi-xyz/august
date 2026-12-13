package blob_test

import (
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/august-dev/august/backend/internal/blob"
	"github.com/august-dev/august/backend/internal/testutil"
)

const key = "orgs/o/runs/r/a"

func TestUploadPinsSizeAndType(t *testing.T) {
	t.Parallel()
	s := blob.New(testutil.NewS3(t))
	if err := s.Ping(t.Context()); err != nil {
		t.Fatal(err)
	}
	body := "hello artifact"
	url, h, err := s.PresignPut(t.Context(), key, "text/plain", int64(len(body)), time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	wrongType := h.Clone()
	wrongType.Set("Content-Type", "text/html")
	if code := testutil.PutPresigned(t, url, wrongType, body); code < 400 {
		t.Errorf("PUT as text/html: %d, want refused", code)
	}
	if code := testutil.PutPresigned(t, url, h, body+"!"); code < 400 {
		t.Errorf("PUT with an extra byte: %d, want refused", code)
	}
	if _, err := s.Head(t.Context(), key); !errors.Is(err, blob.ErrNotFound) {
		t.Fatalf("Head before upload: %v, want ErrNotFound", err)
	}
	if code := testutil.PutPresigned(t, url, h, body); code != http.StatusOK {
		t.Fatalf("PUT: %d", code)
	}
	if obj, err := s.Head(t.Context(), key); err != nil || obj.Size != int64(len(body)) || obj.ContentType != "text/plain" {
		t.Fatalf("Head = %+v, %v", obj, err)
	}
}

func TestDownloadOverridesHeaders(t *testing.T) {
	t.Parallel()
	s := blob.New(testutil.NewS3(t))
	body := "<p>hi</p>"
	url, h, err := s.PresignPut(t.Context(), key, "text/html", int64(len(body)), time.Minute)
	if err != nil || testutil.PutPresigned(t, url, h, body) != http.StatusOK {
		t.Fatalf("upload: %v", err)
	}
	get, err := s.PresignGet(t.Context(), key, "text/plain; charset=utf-8", `attachment; filename="a.txt"`, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	code, got, rh := testutil.Fetch(t, get)
	if code != http.StatusOK || got != body ||
		rh.Get("Content-Disposition") != `attachment; filename="a.txt"` || rh.Get("Content-Type") != "text/plain; charset=utf-8" {
		t.Errorf("GET = %d %q %v", code, got, rh)
	}
}

func TestPingMissingBucket(t *testing.T) {
	t.Parallel()
	cfg := testutil.NewS3(t)
	cfg.Bucket = "does-not-exist"
	if err := blob.New(cfg).Ping(t.Context()); err == nil {
		t.Error("Ping on a missing bucket succeeded")
	}
}

func TestDelete(t *testing.T) {
	t.Parallel()
	s := blob.New(testutil.NewS3(t))
	keys := []string{key + "1", key + "2"}
	for _, k := range keys {
		testutil.PutObject(t, s, k, "x")
	}
	// A key with no object is not an error.
	if err := s.Delete(t.Context(), append(keys, key+"-missing")); err != nil {
		t.Fatal(err)
	}
	for _, k := range keys {
		if _, err := s.Head(t.Context(), k); !errors.Is(err, blob.ErrNotFound) {
			t.Errorf("Head %s after delete: %v", k, err)
		}
	}
	if err := s.Delete(t.Context(), nil); err != nil {
		t.Errorf("Delete(nil): %v", err)
	}
}
