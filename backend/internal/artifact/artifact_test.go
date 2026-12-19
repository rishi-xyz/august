package artifact_test

import (
	"crypto/sha256"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/august-dev/august/backend/internal/artifact"
	"github.com/august-dev/august/backend/internal/blob"
	"github.com/august-dev/august/backend/internal/store"
	"github.com/august-dev/august/backend/internal/testutil"
)

type env struct {
	svc   *artifact.Service
	store *store.Store
	run   store.Run
}

func newEnv(t *testing.T) env {
	t.Helper()
	s := testutil.NewStore(t)
	f := testutil.NewFixture(t, s, "acme", 1)
	run, err := s.CreateRun(t.Context(), f.PushRun())
	if err != nil {
		t.Fatal(err)
	}
	return env{svc: artifact.New(s, blob.New(testutil.NewS3(t))), store: s, run: run}
}

func spec(kind store.ArtifactKind, name, contentType, body string) artifact.Spec {
	sum := sha256.Sum256([]byte(body))
	return artifact.Spec{Kind: kind, Name: name, ContentType: contentType, Bytes: int64(len(body)), SHA256: sum[:]}
}

func TestPrepareRejects(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	good := spec(store.ArtifactKindLog, "boot.log", "text/plain", "ok")
	bad := map[string]artifact.Spec{
		"unknown kind":      spec("core_dump", "x", "text/plain", "x"),
		"html screenshot":   spec(store.ArtifactKindScreenshot, "x.png", "text/html", "x"),
		"empty":             spec(store.ArtifactKindLog, "x.log", "text/plain", ""),
		"too big":           {Kind: store.ArtifactKindScreenshot, Name: "x.png", ContentType: "image/png", Bytes: 21 * artifact.MiB, SHA256: good.SHA256},
		"no hash":           {Kind: store.ArtifactKindLog, Name: "x.log", ContentType: "text/plain", Bytes: 1},
		"path in name":      spec(store.ArtifactKindLog, "../../etc/passwd", "text/plain", "x"),
		"backslash in name": spec(store.ArtifactKindLog, `a\b.log`, "text/plain", "x"),
		"newline in name":   spec(store.ArtifactKindLog, "a\nb.log", "text/plain", "x"),
		"name too long":     spec(store.ArtifactKindLog, strings.Repeat("a", 256), "text/plain", "x"),
		"dot dot":           spec(store.ArtifactKindLog, "..", "text/plain", "x"),
	}
	for name, sp := range bad {
		// A valid spec first: the batch must be refused as a whole.
		if _, err := e.svc.PrepareUploads(t.Context(), e.run, []artifact.Spec{good, sp}); !errors.Is(err, artifact.ErrInvalid) {
			t.Errorf("%s: err = %v, want ErrInvalid", name, err)
		}
	}
	if _, err := e.svc.PrepareUploads(t.Context(), e.run, nil); !errors.Is(err, artifact.ErrInvalid) {
		t.Errorf("empty batch: %v", err)
	}
	if arts, _ := e.store.ListRunArtifacts(t.Context(), store.ListRunArtifactsParams{OrgID: e.run.OrgID, RunID: e.run.ID}); len(arts) != 0 {
		t.Errorf("%d artifacts stored from refused batches", len(arts))
	}
}

// upload PUTs body as the runner would.
func upload(t *testing.T, u artifact.Upload, body string) {
	t.Helper()
	if code := testutil.PutPresigned(t, u.URL, u.Headers, body); code != http.StatusOK {
		t.Fatalf("PUT %s: %d", u.Artifact.Name, code)
	}
}

// download fetches an artifact through a fresh download URL.
func (e env) download(t *testing.T, id uuid.UUID) (string, http.Header) {
	t.Helper()
	url, err := e.svc.DownloadURL(t.Context(), e.run.OrgID, id)
	if err != nil {
		t.Fatal(err)
	}
	_, body, h := testutil.Fetch(t, url)
	return body, h
}

func TestUploadAndDownload(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	png, html := "\x89PNG fake", "<script>alert(1)</script>"
	ups, err := e.svc.PrepareUploads(t.Context(), e.run, []artifact.Spec{
		spec(store.ArtifactKindScreenshot, "home page.png", "image/png", png),
		spec(store.ArtifactKindReport, "report.html", "text/html", html),
	})
	if err != nil {
		t.Fatal(err)
	}
	shot, report := ups[0].Artifact, ups[1].Artifact
	if !strings.HasPrefix(shot.S3Key, "orgs/"+e.run.OrgID.String()+"/runs/"+e.run.ID.String()+"/") || strings.Contains(shot.S3Key, "home") {
		t.Errorf("key %q must be built from IDs only", shot.S3Key)
	}

	if _, err := e.svc.Complete(t.Context(), e.run.OrgID, shot.ID); !errors.Is(err, artifact.ErrNotUploaded) {
		t.Errorf("complete before upload: %v", err)
	}
	if _, err := e.svc.DownloadURL(t.Context(), e.run.OrgID, shot.ID); !errors.Is(err, artifact.ErrNotUploaded) {
		t.Errorf("download before complete: %v", err)
	}
	upload(t, ups[0], png)
	upload(t, ups[1], html)
	for _, a := range []store.Artifact{shot, report} {
		if done, err := e.svc.Complete(t.Context(), e.run.OrgID, a.ID); err != nil || done.UploadedAt == nil {
			t.Fatalf("complete %s: %+v, %v", a.Name, done, err)
		}
	}

	body, h := e.download(t, shot.ID)
	if body != png || h.Get("Content-Type") != "image/png" || !strings.HasPrefix(h.Get("Content-Disposition"), "inline") {
		t.Errorf("screenshot: %q %v", body, h)
	}
	if _, h := e.download(t, report.ID); !strings.HasPrefix(h.Get("Content-Disposition"), "attachment") {
		t.Errorf("an HTML report must download, never render: %v", h)
	}

	if _, err := e.svc.DownloadURL(t.Context(), uuid.New(), shot.ID); !errors.Is(err, artifact.ErrNotFound) {
		t.Errorf("another org: %v, want ErrNotFound", err)
	}
	if arts, _ := e.store.ListRunArtifacts(t.Context(), store.ListRunArtifactsParams{OrgID: e.run.OrgID, RunID: e.run.ID}); len(arts) != 2 {
		t.Errorf("listed %d artifacts, want 2", len(arts))
	}
}

func TestCheckOwned(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	other, err := e.store.CreateRun(t.Context(), testutil.Fixture{Org: store.Org{ID: e.run.OrgID}, Repo: store.Repo{ID: e.run.RepoID}}.PushRun())
	if err != nil {
		t.Fatal(err)
	}
	prepare := func(run store.Run) uuid.UUID {
		t.Helper()
		ups, err := e.svc.PrepareUploads(t.Context(), run, []artifact.Spec{spec(store.ArtifactKindLog, "a.log", "text/plain", "x")})
		if err != nil {
			t.Fatal(err)
		}
		return ups[0].Artifact.ID
	}
	own, theirs := prepare(e.run), prepare(other)
	for name, tc := range map[string]struct {
		ids  []uuid.UUID
		want error
	}{
		"none":              {nil, nil},
		"own":               {[]uuid.UUID{own}, nil},
		"own, twice":        {[]uuid.UUID{own, own}, nil},
		"another run's":     {[]uuid.UUID{own, theirs}, artifact.ErrNotOwned},
		"unknown":           {[]uuid.UUID{uuid.New()}, artifact.ErrNotOwned},
		"unknown, repeated": {[]uuid.UUID{own, uuid.New(), own}, artifact.ErrNotOwned},
	} {
		if err := artifact.CheckOwned(t.Context(), e.store.Queries, e.run, tc.ids); !errors.Is(err, tc.want) || (tc.want == nil && err != nil) {
			t.Errorf("%s: %v, want %v", name, err, tc.want)
		}
	}
}
