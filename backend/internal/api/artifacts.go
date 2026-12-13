package api

import (
	"context"
	"encoding/hex"
	"errors"
	"net/http"

	"github.com/august-dev/august/backend/internal/artifact"
	"github.com/august-dev/august/backend/internal/store"
)

// ListRunArtifacts lists a run's uploaded artifacts.
func (s *Server) ListRunArtifacts(ctx context.Context, req ListRunArtifactsRequestObject) (ListRunArtifactsResponseObject, error) {
	a, err := access(ctx)
	if err != nil {
		return nil, err
	}
	if _, err := s.Store.GetRun(ctx, store.GetRunParams{OrgID: a.Org.ID, ID: req.RunId}); errors.Is(err, store.ErrNotFound) {
		return nil, problem(http.StatusNotFound, "no such run")
	} else if err != nil {
		return nil, err
	}
	rows, err := s.Store.ListRunArtifacts(ctx, store.ListRunArtifactsParams{OrgID: a.Org.ID, RunID: req.RunId})
	if err != nil {
		return nil, err
	}
	out := make(ListRunArtifacts200JSONResponse, len(rows))
	for i, r := range rows {
		out[i] = Artifact{
			Id: r.ID, RunId: r.RunID, Kind: ArtifactKind(r.Kind), Name: r.Name, ContentType: r.ContentType,
			Bytes: r.Bytes, Sha256: hex.EncodeToString(r.Sha256), CreatedAt: r.CreatedAt,
		}
	}
	return out, nil
}

// DownloadArtifact redirects to a short-lived storage URL.
func (s *Server) DownloadArtifact(ctx context.Context, req DownloadArtifactRequestObject) (DownloadArtifactResponseObject, error) {
	a, err := access(ctx)
	if err != nil {
		return nil, err
	}
	url, err := s.Artifacts.DownloadURL(ctx, a.Org.ID, req.ArtifactId)
	if errors.Is(err, artifact.ErrNotFound) || errors.Is(err, artifact.ErrNotUploaded) {
		return nil, problem(http.StatusNotFound, "no such artifact")
	}
	if err != nil {
		return nil, err
	}
	return redirect{location: url}, nil
}

// VisitDownloadArtifactResponse writes the response.
func (r redirect) VisitDownloadArtifactResponse(w http.ResponseWriter) error { return r.write(w) }
