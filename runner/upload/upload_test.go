package upload

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/august-dev/august/runner/client"
	"github.com/august-dev/august/runner/result"
)

// fakeAPI records requests and answers with the next status in fail before
// handing the request to ok.
type fakeAPI struct {
	mu   sync.Mutex
	reqs []*http.Request
	keys []string
	fail []int
	ok   http.HandlerFunc
}

func (f *fakeAPI) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	f.reqs = append(f.reqs, r)
	f.keys = append(f.keys, r.Header.Get("Idempotency-Key"))
	var status int
	if len(f.fail) > 0 {
		status, f.fail = f.fail[0], f.fail[1:]
	}
	f.mu.Unlock()
	if status != 0 {
		w.Header().Set("Content-Type", "application/problem+json")
		w.WriteHeader(status)
		_, _ = io.WriteString(w, `{"type":"about:blank","title":"x","status":0,"detail":"try later"}`)
		return
	}
	f.ok(w, r)
}

func newSession(t *testing.T, f *fakeAPI) *Session {
	t.Helper()
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	s, err := NewSession(Options{BaseURL: srv.URL, RetryWait: time.Millisecond}, uuid.New(), "run-token")
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func noContent(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) }

func TestEventsBatchAndRetryWithTheSameKey(t *testing.T) {
	t.Parallel()
	f := &fakeAPI{fail: []int{http.StatusServiceUnavailable, http.StatusInternalServerError}, ok: noContent}
	s := newSession(t, f)
	events := make([]client.RunnerEvent, 150)
	if err := s.Events(t.Context(), events); err != nil {
		t.Fatal(err)
	}
	// Two failures retried, then two batches (100 + 50).
	if len(f.reqs) != 4 || f.keys[0] == "" || f.keys[0] != f.keys[1] || f.keys[1] != f.keys[2] || f.keys[2] == f.keys[3] {
		t.Fatalf("%d requests, keys %q", len(f.reqs), f.keys)
	}
	if got := f.reqs[0].Header.Get("Authorization"); got != "Bearer run-token" {
		t.Errorf("Authorization = %q", got)
	}
}

func TestRefusalsAreNotRetried(t *testing.T) {
	t.Parallel()
	f := &fakeAPI{fail: []int{http.StatusConflict}, ok: noContent}
	err := newSession(t, f).Events(t.Context(), make([]client.RunnerEvent, 1))
	if e, ok := errors.AsType[*Error](err); !ok || e.Status != http.StatusConflict || e.Detail != "try later" || len(f.reqs) != 1 {
		t.Fatalf("err = %v after %d requests", err, len(f.reqs))
	}
}

func TestGivesUpAfterMaxAttempts(t *testing.T) {
	t.Parallel()
	f := &fakeAPI{fail: []int{502, 502, 502, 502, 502}, ok: noContent}
	err := newSession(t, f).Events(t.Context(), make([]client.RunnerEvent, 1))
	if e, ok := errors.AsType[*Error](err); !ok || e.Status != http.StatusBadGateway || len(f.reqs) != maxAttempts {
		t.Fatalf("err = %v after %d requests", err, len(f.reqs))
	}
}

// TestRegisterIsNotRepeatedAfterAServerError: a 500 may mean the run was
// created, and registration has no Idempotency-Key, so it is not sent
// again; a 503 means it was not, so it is.
func TestRegisterIsNotRepeatedAfterAServerError(t *testing.T) {
	t.Parallel()
	run := uuid.New()
	f := &fakeAPI{ok: func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(client.RegisteredRun{Run: client.Run{Id: run}, RunToken: "rt"})
	}}
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	o := Options{BaseURL: srv.URL, RetryWait: time.Millisecond}

	f.fail = []int{http.StatusInternalServerError}
	if _, _, err := Register(t.Context(), o, "aug_x", client.RegisterRun{}); err == nil || len(f.reqs) != 1 {
		t.Fatalf("after a 500: %v, %d requests", err, len(f.reqs))
	}
	f.fail = []int{http.StatusServiceUnavailable}
	s, reg, err := Register(t.Context(), o, "aug_x", client.RegisterRun{})
	if err != nil || s.Run != run || reg.RunToken != "rt" || len(f.reqs) != 3 {
		t.Fatalf("after a 503: %v, %+v, %d requests", err, reg, len(f.reqs))
	}
	if got := f.reqs[2].Header.Get("Authorization"); got != "Bearer aug_x" {
		t.Errorf("Authorization = %q", got)
	}
}

func TestUploadPutsWithoutTheRunToken(t *testing.T) {
	t.Parallel()
	var put *http.Request
	var putBody string
	storage := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		put, putBody = r, string(b)
	}))
	t.Cleanup(storage.Close)
	id := uuid.New()
	f := &fakeAPI{ok: func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if strings.HasSuffix(r.URL.Path, "/complete") {
			_ = json.NewEncoder(w).Encode(client.Artifact{Id: id})
			return
		}
		var req client.PrepareArtifacts
		_ = json.NewDecoder(r.Body).Decode(&req)
		a := req.Artifacts[0]
		_ = json.NewEncoder(w).Encode(client.PreparedArtifacts{Uploads: []client.PreparedArtifact{{
			Artifact: client.Artifact{Id: id, Bytes: a.Bytes, Name: a.Name, Sha256: a.Sha256},
			Url:      storage.URL + "/obj", Headers: map[string]string{"Content-Type": a.ContentType},
		}}})
	}}
	s := newSession(t, f)
	p := filepath.Join(t.TempDir(), "console.log")
	if err := os.WriteFile(p, []byte("hello"), 0o600); err != nil {
		t.Fatal(err)
	}
	ids, err := s.Upload(t.Context(), []result.File{{Kind: client.ArtifactKindLog, Path: p, ContentType: "text/plain"}})
	if err != nil || ids[p] != id {
		t.Fatalf("upload = %v, %v", ids, err)
	}
	if put == nil || putBody != "hello" || put.Header.Get("Authorization") != "" || put.Header.Get("Content-Type") != "text/plain" {
		t.Fatalf("PUT %v %q", put, putBody)
	}
}

func TestFiles(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	shot := filepath.Join(dir, "s.png")
	if err := os.WriteFile(shot, []byte("\x89PNG\r\n\x1a\n...."), 0o600); err != nil {
		t.Fatal(err)
	}
	log := result.File{Kind: client.ArtifactKindLog, Path: filepath.Join(dir, "c.log"), ContentType: "text/plain"}
	if err := os.WriteFile(log.Path, []byte("GET / 200"), 0o600); err != nil {
		t.Fatal(err)
	}
	step := result.FlowStep{Screenshot: shot}
	run := result.Run{
		Files:    []result.File{log},
		Flows:    []result.Flow{{Steps: []result.FlowStep{step, step}}},
		Findings: []result.Finding{{EvidenceFiles: []string{shot, log.Path}}},
	}
	files, err := Files(run)
	want := []result.File{log, {Kind: client.ArtifactKindScreenshot, Path: shot, ContentType: "image/png"}}
	if err != nil || len(files) != 2 || files[0] != want[0] || files[1] != want[1] {
		t.Fatalf("Files = %+v, %v", files, err)
	}
	run.Findings[0].EvidenceFiles = []string{filepath.Join(dir, "elsewhere.png")}
	if _, err := Files(run); !errors.Is(err, ErrUnknownEvidence) {
		t.Errorf("unknown evidence: %v", err)
	}
	run.Flows[0].Steps[0].Screenshot = log.Path
	if _, err := Files(run); !errors.Is(err, result.ErrNotImage) {
		t.Errorf("a screenshot that is not an image: %v", err)
	}
}
