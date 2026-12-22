package api

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/google/uuid"

	"github.com/august-dev/august/backend/internal/store"
)

// ListRunFindings lists a run's findings, most severe first.
func (s *Server) ListRunFindings(ctx context.Context, req ListRunFindingsRequestObject) (ListRunFindingsResponseObject, error) {
	run, err := s.orgRun(ctx, req.RunId)
	if err != nil {
		return nil, err
	}
	rows, err := s.Store.ListFindingsByRun(ctx, store.ListFindingsByRunParams{OrgID: run.OrgID, RunID: run.ID})
	if err != nil {
		return nil, err
	}
	links, err := s.Store.ListRunEvidence(ctx, store.ListRunEvidenceParams{OrgID: run.OrgID, RunID: run.ID})
	if err != nil {
		return nil, err
	}
	evidence := map[uuid.UUID][]uuid.UUID{}
	for _, l := range links {
		evidence[l.FindingID] = append(evidence[l.FindingID], l.ArtifactID)
	}
	out := make(ListRunFindings200JSONResponse, len(rows))
	for i, f := range rows {
		if out[i], err = toFinding(f, evidence[f.ID]); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// toFinding maps a finding and its evidence to the API shape.
func toFinding(f store.Finding, evidence []uuid.UUID) (Finding, error) {
	out := Finding{
		Id: f.ID, RunId: f.RunID, Phase: Phase(f.Phase), Kind: FindingKind(f.Kind), Severity: Severity(f.Severity),
		Title: f.Title, Detail: optional(f.Detail), Fingerprint: f.Fingerprint, Evidence: &evidence, ReproSteps: &f.ReproSteps,
		SuggestedFix: f.SuggestedFix, FixConfidence: f.FixConfidence, Confidence: f.Confidence,
		Status: FindingStatus(f.Status), IsNew: f.IsNew,
	}
	if evidence == nil {
		out.Evidence = nil
	}
	if f.ReproAttempts != nil && f.ReproFailures != nil {
		out.Reproduction = &Reproduction{Attempts: int(*f.ReproAttempts), Failures: int(*f.ReproFailures)}
	}
	if err := json.Unmarshal(f.Location, &out.Location); err != nil {
		return Finding{}, fmt.Errorf("decode the location of finding %s: %w", f.ID, err)
	}
	return out, nil
}
