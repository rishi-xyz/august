// Package artifact manages run artifacts (screenshots, videos, traces, logs,
// HAR, SARIF, reports): it checks what may be uploaded, hands out presigned
// upload URLs, verifies uploads, and signs short-lived download URLs.
// Objects are keyed by IDs only (orgs/<org>/runs/<run>/<artifact>), so a
// file name never reaches a storage path.
package artifact

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"mime"
	"net/http"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/google/uuid"

	"github.com/august-dev/august/backend/internal/blob"
	"github.com/august-dev/august/backend/internal/store"
)

// URL lifetimes: at most 5 minutes (threat T9).
const (
	UploadTTL   = 5 * time.Minute
	DownloadTTL = 5 * time.Minute
)

// maxBatch bounds one PrepareUploads call.
const maxBatch = 100

// MiB is 2^20 bytes.
const MiB = 1 << 20

// rule is what an artifact kind may contain.
type rule struct {
	types    []string
	maxBytes int64
	// inline kinds are media a browser renders without running anything;
	// every other kind downloads as an attachment, so an HTML report can
	// never run script on the storage origin.
	inline bool
}

// rules lists, per kind, the allowed content types and size cap.
var rules = map[store.ArtifactKind]rule{
	store.ArtifactKindScreenshot: {types: []string{"image/png", "image/jpeg", "image/webp"}, maxBytes: 20 * MiB, inline: true},
	store.ArtifactKindVideo:      {types: []string{"video/webm", "video/mp4"}, maxBytes: 500 * MiB, inline: true},
	store.ArtifactKindTrace:      {types: []string{"application/zip"}, maxBytes: 200 * MiB},
	store.ArtifactKindLog:        {types: []string{"text/plain"}, maxBytes: 50 * MiB},
	store.ArtifactKindHar:        {types: []string{"application/json"}, maxBytes: 100 * MiB},
	store.ArtifactKindSarif:      {types: []string{"application/sarif+json", "application/json"}, maxBytes: 50 * MiB},
	store.ArtifactKindReport:     {types: []string{"application/json", "text/markdown", "text/html"}, maxBytes: 50 * MiB},
}

// Errors.
var (
	ErrInvalid     = errors.New("invalid artifact")
	ErrNotFound    = errors.New("no such artifact")
	ErrNotUploaded = errors.New("artifact not uploaded")
	ErrNotOwned    = errors.New("not an artifact of this run")
)

// Spec describes one file a runner wants to upload.
type Spec struct {
	Kind        store.ArtifactKind
	Name        string // a file name, no directories
	ContentType string
	Bytes       int64
	SHA256      []byte // reported by the runner; size and type are enforced by the signature
}

// Upload is one prepared upload: PUT the file to URL with Headers before ExpiresAt.
type Upload struct {
	Artifact  store.Artifact
	URL       string
	Headers   http.Header
	ExpiresAt time.Time
}

// Service implements artifacts.
type Service struct {
	store *store.Store
	blob  *blob.Store
}

// New returns a Service.
func New(s *store.Store, b *blob.Store) *Service { return &Service{store: s, blob: b} }

// PrepareUploads validates specs and records one pending artifact per spec
// for run, returning a presigned upload for each. Nothing is stored for any
// spec if one is invalid.
func (s *Service) PrepareUploads(ctx context.Context, run store.Run, specs []Spec) ([]Upload, error) {
	if len(specs) == 0 || len(specs) > maxBatch {
		return nil, fmt.Errorf("%w: send 1 to %d artifacts at a time", ErrInvalid, maxBatch)
	}
	for i, sp := range specs {
		if err := validate(sp); err != nil {
			return nil, fmt.Errorf("artifact %d (%q): %w", i, sp.Name, err)
		}
	}
	expires := time.Now().Add(UploadTTL)
	uploads := make([]Upload, len(specs))
	err := s.store.WithTx(ctx, func(tx *store.Tx) error {
		for i, sp := range specs {
			id, err := uuid.NewV7()
			if err != nil {
				return fmt.Errorf("artifact id: %w", err)
			}
			a, err := tx.CreateArtifact(ctx, store.CreateArtifactParams{
				ID: id, OrgID: run.OrgID, RunID: run.ID, Kind: sp.Kind, S3Key: key(run, id), Name: sp.Name,
				ContentType: sp.ContentType, Bytes: sp.Bytes, Sha256: sp.SHA256,
			})
			if err != nil {
				return fmt.Errorf("record artifact: %w", err)
			}
			url, headers, err := s.blob.PresignPut(ctx, a.S3Key, a.ContentType, a.Bytes, UploadTTL)
			if err != nil {
				return err
			}
			uploads[i] = Upload{Artifact: a, URL: url, Headers: headers, ExpiresAt: expires}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return uploads, nil
}

// Complete marks an artifact uploaded once storage holds an object of the
// declared size and type.
func (s *Service) Complete(ctx context.Context, orgID, id uuid.UUID) (store.Artifact, error) {
	a, err := s.get(ctx, orgID, id)
	if err != nil {
		return store.Artifact{}, err
	}
	obj, err := s.blob.Head(ctx, a.S3Key)
	if errors.Is(err, blob.ErrNotFound) {
		return store.Artifact{}, ErrNotUploaded
	}
	if err != nil {
		return store.Artifact{}, err
	}
	if obj.Size != a.Bytes || obj.ContentType != a.ContentType {
		return store.Artifact{}, fmt.Errorf("%w: stored %d bytes of %s, declared %d of %s", ErrNotUploaded, obj.Size, obj.ContentType, a.Bytes, a.ContentType)
	}
	return s.store.MarkArtifactUploaded(ctx, store.MarkArtifactUploadedParams{OrgID: orgID, ID: id})
}

// DownloadURL signs a short-lived URL for an uploaded artifact.
func (s *Service) DownloadURL(ctx context.Context, orgID, id uuid.UUID) (string, error) {
	a, err := s.get(ctx, orgID, id)
	if err != nil {
		return "", err
	}
	if a.UploadedAt == nil {
		return "", ErrNotUploaded
	}
	disposition := "attachment"
	if rules[a.Kind].inline {
		disposition = "inline"
	}
	return s.blob.PresignGet(ctx, a.S3Key, a.ContentType, mime.FormatMediaType(disposition, map[string]string{"filename": a.Name}), DownloadTTL)
}

func (s *Service) get(ctx context.Context, orgID, id uuid.UUID) (store.Artifact, error) {
	a, err := s.store.GetArtifact(ctx, store.GetArtifactParams{OrgID: orgID, ID: id})
	if errors.Is(err, store.ErrNotFound) {
		return store.Artifact{}, ErrNotFound
	}
	if err != nil {
		return store.Artifact{}, fmt.Errorf("load artifact: %w", err)
	}
	return a, nil
}

// CheckOwned returns ErrNotOwned unless every id is an artifact of run, so
// a runner can refer only to its own run's artifacts. q is the store's
// queries or a transaction's.
func CheckOwned(ctx context.Context, q *store.Queries, run store.Run, ids []uuid.UUID) error {
	if len(ids) == 0 {
		return nil
	}
	set := make(map[uuid.UUID]bool, len(ids))
	for _, id := range ids {
		set[id] = true
	}
	n, err := q.CountRunArtifacts(ctx, store.CountRunArtifactsParams{OrgID: run.OrgID, RunID: run.ID, Ids: slices.Collect(maps.Keys(set))})
	if err != nil {
		return fmt.Errorf("load artifacts: %w", err)
	}
	if int(n) != len(set) {
		return ErrNotOwned
	}
	return nil
}

// key is where an artifact's object lives.
func key(run store.Run, id uuid.UUID) string {
	return fmt.Sprintf("orgs/%s/runs/%s/%s", run.OrgID, run.ID, id)
}

// validate checks a spec against its kind's rule.
func validate(sp Spec) error {
	r, ok := rules[sp.Kind]
	switch {
	case !ok:
		return fmt.Errorf("%w: unknown kind %q", ErrInvalid, sp.Kind)
	case !slices.Contains(r.types, sp.ContentType):
		return fmt.Errorf("%w: %s may be %s, not %q", ErrInvalid, sp.Kind, strings.Join(r.types, ", "), sp.ContentType)
	case sp.Bytes <= 0 || sp.Bytes > r.maxBytes:
		return fmt.Errorf("%w: %s must be 1 byte to %d MiB", ErrInvalid, sp.Kind, r.maxBytes/MiB)
	case len(sp.SHA256) != 32:
		return fmt.Errorf("%w: sha256 must be 32 bytes", ErrInvalid)
	case !validName(sp.Name):
		return fmt.Errorf("%w: name must be a file name of 1 to 255 bytes, without slashes or control characters", ErrInvalid)
	}
	return nil
}

func validName(n string) bool {
	if n == "" || len(n) > 255 || n == "." || n == ".." || strings.ContainsAny(n, `/\`) {
		return false
	}
	return !strings.ContainsFunc(n, unicode.IsControl)
}
