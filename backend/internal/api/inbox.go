package api

import (
	"context"
	"errors"
	"net/http"

	"github.com/august-dev/august/backend/internal/store"
	"github.com/august-dev/august/backend/internal/triage"
)

const (
	// maxInbox is how many findings the inbox lists; filters narrow it further.
	maxInbox = 200
	// maxHistory is how many runs a finding's history goes back.
	maxHistory = 20
)

// ListFindings lists the org's current findings in one status.
func (s *Server) ListFindings(ctx context.Context, req ListFindingsRequestObject) (ListFindingsResponseObject, error) {
	a, err := access(ctx)
	if err != nil {
		return nil, err
	}
	status := FindingStatusOpen
	if req.Params.Status != nil {
		status = *req.Params.Status
	}
	if !status.Valid() || req.Params.Kind != nil && !req.Params.Kind.Valid() {
		return nil, problem(http.StatusBadRequest, "unknown status or kind")
	}
	rows, err := s.Store.ListInbox(ctx, store.ListInboxParams{
		OrgID: a.Org.ID, Status: store.FindingStatus(status), RepoID: req.Params.RepoId, Kind: (*store.FindingKind)(req.Params.Kind), MaxFindings: maxInbox,
	})
	if err != nil {
		return nil, err
	}
	out := FindingInbox{Findings: make([]InboxFinding, len(rows))}
	for i, r := range rows {
		out.Total = r.Total
		if out.Findings[i], err = toInboxFinding(store.GetInboxFindingRow{Finding: r.Finding, RepoFullName: r.RepoFullName, Branch: r.Branch, PrNumber: r.PrNumber}); err != nil {
			return nil, err
		}
	}
	return ListFindings200JSONResponse(out), nil
}

// GetFinding returns a finding with its evidence, history and suppression.
func (s *Server) GetFinding(ctx context.Context, req GetFindingRequestObject) (GetFindingResponseObject, error) {
	a, err := access(ctx)
	if err != nil {
		return nil, err
	}
	row, err := s.Store.GetInboxFinding(ctx, store.GetInboxFindingParams{OrgID: a.Org.ID, ID: req.FindingId})
	if errors.Is(err, store.ErrNotFound) {
		return nil, problem(http.StatusNotFound, "no such finding")
	}
	if err != nil {
		return nil, err
	}
	f := row.Finding
	files, err := s.Store.ListFindingArtifacts(ctx, store.ListFindingArtifactsParams{OrgID: f.OrgID, FindingID: f.ID})
	if err != nil {
		return nil, err
	}
	past, err := s.Store.ListFindingHistory(ctx, store.ListFindingHistoryParams{OrgID: f.OrgID, RepoID: f.RepoID, Fingerprint: f.Fingerprint, MaxRuns: maxHistory})
	if err != nil {
		return nil, err
	}
	out := FindingDetail{Evidence: make([]Artifact, len(files)), History: make([]FindingOccurrence, len(past))}
	if out.Found, err = toInboxFinding(row); err != nil {
		return nil, err
	}
	for i, file := range files {
		out.Evidence[i] = toArtifact(file)
	}
	for i, p := range past {
		out.History[i] = FindingOccurrence{
			FindingId: p.ID, RunId: p.RunID, RunCreatedAt: p.RunCreatedAt, Branch: p.Branch, PrNumber: p.PrNumber, Status: FindingStatus(p.Status), IsNew: p.IsNew,
		}
	}
	if f.SuppressionID != nil {
		sup, err := s.Store.GetSuppression(ctx, store.GetSuppressionParams{OrgID: f.OrgID, ID: *f.SuppressionID})
		if err != nil {
			return nil, err
		}
		out.Suppression = &FindingSuppression{Scope: SuppressionScope(sup.Scope), Reason: sup.Reason, CreatedAt: sup.CreatedAt}
	}
	return GetFinding200JSONResponse(out), nil
}

// TriageFindings applies a person's decision to findings.
func (s *Server) TriageFindings(ctx context.Context, req TriageFindingsRequestObject) (TriageFindingsResponseObject, error) {
	a, userID, err := accessAndIdentity(ctx)
	if err != nil {
		return nil, err
	}
	d := triage.Decision{OrgID: a.Org.ID, UserID: userID, Findings: req.Body.FindingIds, Status: store.FindingStatus(req.Body.Status), Reason: deref(req.Body.Reason)}
	if req.Body.Scope != nil {
		d.Scope = triage.Scope(*req.Body.Scope)
	}
	err = triage.Decide(ctx, s.Store, d)
	switch {
	case errors.Is(err, triage.ErrInvalid):
		return nil, problem(http.StatusBadRequest, err.Error())
	case errors.Is(err, triage.ErrNoFinding):
		return nil, problem(http.StatusNotFound, "no such finding")
	case errors.Is(err, triage.ErrRunGoing):
		return nil, problem(http.StatusConflict, triage.ErrRunGoing.Error())
	case err != nil:
		return nil, err
	}
	return TriageFindings204Response{}, nil
}

// toInboxFinding maps a finding and where it was found to the API shape.
func toInboxFinding(r store.GetInboxFindingRow) (InboxFinding, error) {
	f, err := toFinding(r.Finding, nil)
	return InboxFinding{Finding: f, RepoId: r.Finding.RepoID, RepoFullName: r.RepoFullName, Branch: r.Branch, PrNumber: r.PrNumber}, err
}
