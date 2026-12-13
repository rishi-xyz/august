package api

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/august-dev/august/backend/internal/artifact"
	"github.com/august-dev/august/backend/internal/blob"
	"github.com/august-dev/august/backend/internal/store"
	"github.com/august-dev/august/backend/internal/testutil"
)

func TestArtifacts(t *testing.T) {
	t.Parallel()
	s3 := testutil.NewS3(t)
	e := newRunsEnv(t, func(o *Options) { o.S3 = s3 })
	_, run := e.start(t, e.owner, e.web, `{}`)

	// Upload as the runner will (its HTTP endpoint arrives with run tokens).
	svc := artifact.New(e.db, blob.New(s3))
	acme := e.me(t, e.owner.session).Orgs[0].Id
	r, err := e.db.GetRun(t.Context(), store.GetRunParams{OrgID: acme, ID: run.Id})
	if err != nil {
		t.Fatal(err)
	}
	body := "\x89PNG screenshot"
	sum := sha256.Sum256([]byte(body))
	ups, err := svc.PrepareUploads(t.Context(), r, []artifact.Spec{{Kind: store.ArtifactKindScreenshot, Name: "home.png", ContentType: "image/png", Bytes: int64(len(body)), SHA256: sum[:]}})
	if err != nil {
		t.Fatal(err)
	}
	if code := testutil.PutPresigned(t, ups[0].URL, ups[0].Headers, body); code != http.StatusOK {
		t.Fatalf("PUT: %d", code)
	}
	id := ups[0].Artifact.ID.String()
	download := req{method: "GET", path: "/v1/orgs/acme/artifacts/" + id + "/download"}
	if got := e.as(t, e.viewer, download); got != http.StatusNotFound {
		t.Errorf("download before the upload is confirmed: %d, want 404", got)
	}
	if _, err := svc.Complete(t.Context(), acme, ups[0].Artifact.ID); err != nil {
		t.Fatal(err)
	}

	rec := e.do(t, req{method: "GET", path: "/v1/orgs/acme/runs/" + run.Id.String() + "/artifacts", session: e.viewer.session})
	var arts []Artifact
	if json.Unmarshal(rec.Body.Bytes(), &arts) != nil || len(arts) != 1 || arts[0].Name != "home.png" || arts[0].Sha256 != hex.EncodeToString(sum[:]) {
		t.Fatalf("list: %d %s", rec.Code, rec.Body)
	}
	rec = e.do(t, req{method: download.method, path: download.path, session: e.viewer.session})
	if rec.Code != http.StatusFound || rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("download: %d %v", rec.Code, rec.Header())
	}
	if _, got, _ := testutil.Fetch(t, rec.Header().Get("Location")); got != body {
		t.Errorf("downloaded %q", got)
	}

	outsider := e.newUser(t, "outsider@example.com")
	if got := e.as(t, outsider, download); got != http.StatusNotFound {
		t.Errorf("outsider download: %d", got)
	}
	if got := e.as(t, e.viewer, req{method: "GET", path: "/v1/orgs/acme/runs/" + id + "/artifacts"}); got != http.StatusNotFound {
		t.Errorf("artifacts of an unknown run: %d", got)
	}
}
