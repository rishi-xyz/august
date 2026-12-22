// Package flow stores flows (checklist 4.4,
// .docs/03-architecture/test-agent.md): the drafts exploring records, the
// versions people approve for replay, the versions healing proposes, and
// how each flow run went, step by step.
//
// A version's steps are the replay source: structured actions the agent
// runs, never code it evaluates. Its script is the same flow as a
// Playwright Test file, kept for review and export. Steps arrive already
// checked against the contract's Step (package api); this package checks
// what the contract cannot: whose run, repository and artifacts they are.
package flow

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/google/uuid"

	"github.com/august-dev/august/backend/internal/artifact"
	"github.com/august-dev/august/backend/internal/store"
)

// Errors.
var (
	// ErrNotFound is a flow or version that is not the caller's to see.
	ErrNotFound = errors.New("no such flow version")
	// ErrInvalid is a report that cannot be recorded as sent.
	ErrInvalid = errors.New("invalid flow report")
	// ErrRetired is approving a retired version.
	ErrRetired = errors.New("the version is retired")
)

// maxSlug bounds a slug made from a flow's name.
const maxSlug = 60

// Draft is a flow exploring recorded.
type Draft struct {
	Name, Description string
	// Steps is the JSON array of the flow's steps.
	Steps  []byte
	Script string
}

// Step is one step's outcome in a flow run.
type Step struct {
	Action, Code string
	Status       store.StepStatus
	DurationMs   int32
	Error        *string
	// Screenshot is an artifact of the run.
	Screenshot *uuid.UUID
	// HealedFrom is the JSON target the step had before healing.
	HealedFrom []byte
}

// Run is how running one version went.
type Run struct {
	VersionID  uuid.UUID
	Mode       store.FlowRunMode
	Status     store.FlowRunStatus
	DurationMs int32
	Steps      []Step
	// Coverage is the repository's files the run executed; nil when not
	// measured. A passed replay's becomes the version's coverage.
	Coverage []string
	// Artifacts recorded the whole run: video, trace, network and console logs.
	Artifacts []uuid.UUID
}

// Service stores flows.
type Service struct{ store *store.Store }

// New returns a Service.
func New(s *store.Store) *Service { return &Service{store: s} }

// Slug is the URL name for a flow called name: lower-case letters and
// digits, other runs of characters folded to '-', "flow" when none are left.
func Slug(name string) string {
	var b strings.Builder
	dash := false
	for _, r := range strings.ToLower(name) {
		if r < 128 && (r >= 'a' && r <= 'z' || r >= '0' && r <= '9') {
			if dash && b.Len() > 0 {
				b.WriteByte('-')
			}
			b.WriteRune(r)
			dash = false
			continue
		}
		dash = true
	}
	s := b.String()
	if len(s) > maxSlug {
		s = strings.TrimRight(s[:maxSlug], "-")
	}
	if s == "" {
		return "flow"
	}
	return s
}

// SaveDrafts stores each draft as a draft version of the run's repository's
// flow with the draft's slug, creating the flow if missing. A draft whose
// steps equal a live version's returns that version instead.
func (s *Service) SaveDrafts(ctx context.Context, run store.Run, drafts []Draft) ([]store.FlowVersion, error) {
	out := make([]store.FlowVersion, len(drafts))
	err := s.store.WithTx(ctx, func(tx *store.Tx) error {
		for i, d := range drafts {
			f, err := tx.UpsertFlow(ctx, store.UpsertFlowParams{
				OrgID: run.OrgID, RepoID: run.RepoID, Name: d.Name, Slug: Slug(d.Name), Origin: store.FlowOriginExplored,
			})
			if err != nil {
				return fmt.Errorf("draft %d: store flow: %w", i, err)
			}
			if out[i], err = newVersion(ctx, tx, run, f, store.CreateFlowVersionParams{
				Status: store.FlowVersionStatusDraft, Description: d.Description, Steps: d.Steps, Script: d.Script,
			}); err != nil {
				return fmt.Errorf("draft %d: %w", i, err)
			}
		}
		return nil
	})
	return out, err
}

// SaveHealed stores steps and script as a healed version of the version
// from, which must be one of the run's repository's.
func (s *Service) SaveHealed(ctx context.Context, run store.Run, from uuid.UUID, steps []byte, script string) (store.FlowVersion, error) {
	var out store.FlowVersion
	err := s.store.WithTx(ctx, func(tx *store.Tx) error {
		src, err := repoVersion(ctx, tx.Queries, run, from)
		if err != nil {
			return err
		}
		f, err := tx.LockFlow(ctx, store.LockFlowParams{OrgID: run.OrgID, ID: src.FlowID})
		if err != nil {
			return fmt.Errorf("lock flow: %w", err)
		}
		out, err = newVersion(ctx, tx, run, f, store.CreateFlowVersionParams{
			Status: store.FlowVersionStatusHealed, Description: src.Description, Steps: steps, Script: script, HealedFromID: &src.ID,
		})
		return err
	})
	return out, err
}

// newVersion stores p as the next version of the locked flow f, made by
// run, unless a live version has the same steps: then it returns that one.
func newVersion(ctx context.Context, tx *store.Tx, run store.Run, f store.Flow, p store.CreateFlowVersionParams) (store.FlowVersion, error) {
	same, err := tx.FindLiveFlowVersion(ctx, store.FindLiveFlowVersionParams{OrgID: f.OrgID, FlowID: f.ID, Steps: p.Steps})
	if err == nil {
		return same, nil
	}
	if !errors.Is(err, store.ErrNotFound) {
		return store.FlowVersion{}, fmt.Errorf("find version: %w", err)
	}
	p.OrgID, p.FlowID, p.CreatedFromRunID = f.OrgID, f.ID, &run.ID
	v, err := tx.CreateFlowVersion(ctx, p)
	if err != nil {
		return store.FlowVersion{}, fmt.Errorf("store version: %w", err)
	}
	return v, nil
}

// repoVersion loads version id if it belongs to one of run's repository's flows.
func repoVersion(ctx context.Context, q *store.Queries, run store.Run, id uuid.UUID) (store.FlowVersion, error) {
	v, err := q.GetRepoFlowVersion(ctx, store.GetRepoFlowVersionParams{OrgID: run.OrgID, ID: id, RepoID: run.RepoID})
	if errors.Is(err, store.ErrNotFound) {
		return store.FlowVersion{}, ErrNotFound
	}
	if err != nil {
		return store.FlowVersion{}, fmt.Errorf("load version: %w", err)
	}
	return v, nil
}

// Record stores how running a version of the run's repository went. Every
// screenshot and recording must be an artifact of the run. A passed replay that measured
// coverage replaces the version's, which impact mode selects flows by:
// only a replay runs exactly the version's steps, and only a passed one
// ran all of them.
func (s *Service) Record(ctx context.Context, run store.Run, r Run) (store.FlowRun, error) {
	if !r.Mode.Valid() || !finished(r.Status) {
		return store.FlowRun{}, fmt.Errorf("%w: mode %q, status %q: a flow run is reported once it has passed, failed or been skipped", ErrInvalid, r.Mode, r.Status)
	}
	files := slices.Clone(r.Artifacts)
	for _, st := range r.Steps {
		if st.Screenshot != nil {
			files = append(files, *st.Screenshot)
		}
	}
	var out store.FlowRun
	err := s.store.WithTx(ctx, func(tx *store.Tx) error {
		if _, err := repoVersion(ctx, tx.Queries, run, r.VersionID); err != nil {
			return err
		}
		if err := artifact.CheckOwned(ctx, tx.Queries, run, files); errors.Is(err, artifact.ErrNotOwned) {
			return fmt.Errorf("%w: a screenshot or recording: %w", ErrInvalid, err)
		} else if err != nil {
			return err
		}
		var err error
		out, err = tx.CreateFlowRun(ctx, store.CreateFlowRunParams{
			OrgID: run.OrgID, RunID: run.ID, FlowVersionID: r.VersionID, Mode: r.Mode, Status: r.Status, DurationMs: &r.DurationMs,
		})
		if err != nil {
			return fmt.Errorf("store flow run: %w", err)
		}
		if err := recordParts(ctx, tx, out, r); err != nil {
			return err
		}
		if r.Coverage == nil || r.Mode != store.FlowRunModeReplay || r.Status != store.FlowRunStatusPassed {
			return nil
		}
		if err := tx.SetFlowVersionCoverage(ctx, store.SetFlowVersionCoverageParams{
			OrgID: run.OrgID, ID: r.VersionID, CoverageFiles: r.Coverage,
		}); err != nil {
			return fmt.Errorf("store coverage: %w", err)
		}
		return nil
	})
	return out, err
}

// recordParts stores the steps and recordings of flow run fr.
func recordParts(ctx context.Context, tx *store.Tx, fr store.FlowRun, r Run) error {
	if len(r.Artifacts) > 0 {
		if err := tx.AddFlowRunArtifacts(ctx, store.AddFlowRunArtifactsParams{
			OrgID: fr.OrgID, RunID: fr.RunID, FlowRunID: fr.ID, ArtifactIds: r.Artifacts,
		}); err != nil {
			return fmt.Errorf("store recordings: %w", err)
		}
	}
	for i, st := range r.Steps {
		if err := tx.CreateStep(ctx, store.CreateStepParams{
			OrgID: fr.OrgID, RunID: fr.RunID, FlowRunID: fr.ID, Index: int32(i), Action: st.Action, Code: st.Code, //nolint:gosec // at most 100 steps
			Status: st.Status, DurationMs: &st.DurationMs, Error: st.Error, ScreenshotArtifactID: st.Screenshot, HealedFrom: st.HealedFrom,
		}); err != nil {
			return fmt.Errorf("store step %d: %w", i, err)
		}
	}
	return nil
}

// finished reports whether a flow run in status s is over.
func finished(s store.FlowRunStatus) bool {
	return s == store.FlowRunStatusPassed || s == store.FlowRunStatusFailed || s == store.FlowRunStatusSkipped
}

// Approve makes version number n of the org's flow the one replay runs,
// retiring the flow's previously approved version. Approving the approved
// version changes nothing; a retired one is ErrRetired.
func (s *Service) Approve(ctx context.Context, orgID, flowID uuid.UUID, n int32, by uuid.UUID) (store.FlowVersion, error) {
	var out store.FlowVersion
	err := s.store.WithTx(ctx, func(tx *store.Tx) error {
		if _, err := tx.LockFlow(ctx, store.LockFlowParams{OrgID: orgID, ID: flowID}); errors.Is(err, store.ErrNotFound) {
			return ErrNotFound
		} else if err != nil {
			return fmt.Errorf("lock flow: %w", err)
		}
		v, err := tx.GetFlowVersion(ctx, store.GetFlowVersionParams{OrgID: orgID, FlowID: flowID, Version: n})
		if errors.Is(err, store.ErrNotFound) {
			return ErrNotFound
		}
		if err != nil {
			return fmt.Errorf("load version: %w", err)
		}
		switch v.Status {
		case store.FlowVersionStatusApproved:
			out = v
			return nil
		case store.FlowVersionStatusRetired:
			return ErrRetired
		}
		if err := tx.RetireApprovedFlowVersion(ctx, store.RetireApprovedFlowVersionParams{OrgID: orgID, FlowID: flowID}); err != nil {
			return fmt.Errorf("retire approved version: %w", err)
		}
		if out, err = tx.ApproveFlowVersion(ctx, store.ApproveFlowVersionParams{OrgID: orgID, ID: v.ID, ApprovedBy: &by}); err != nil {
			return fmt.Errorf("approve: %w", err)
		}
		return nil
	})
	return out, err
}

// Version loads version number n of the org's flow, with the flow.
func (s *Service) Version(ctx context.Context, orgID, flowID uuid.UUID, n int32) (store.Flow, store.FlowVersion, error) {
	f, err := s.store.GetFlow(ctx, store.GetFlowParams{OrgID: orgID, ID: flowID})
	if err == nil {
		var v store.FlowVersion
		v, err = s.store.GetFlowVersion(ctx, store.GetFlowVersionParams{OrgID: orgID, FlowID: flowID, Version: n})
		if err == nil {
			return f, v, nil
		}
	}
	if errors.Is(err, store.ErrNotFound) {
		return store.Flow{}, store.FlowVersion{}, ErrNotFound
	}
	return store.Flow{}, store.FlowVersion{}, fmt.Errorf("load version: %w", err)
}

// Versions lists the org's flow's versions, newest first.
func (s *Service) Versions(ctx context.Context, orgID, flowID uuid.UUID) ([]store.FlowVersion, error) {
	if _, err := s.store.GetFlow(ctx, store.GetFlowParams{OrgID: orgID, ID: flowID}); errors.Is(err, store.ErrNotFound) {
		return nil, ErrNotFound
	} else if err != nil {
		return nil, fmt.Errorf("load flow: %w", err)
	}
	vs, err := s.store.ListFlowVersions(ctx, store.ListFlowVersionsParams{OrgID: orgID, FlowID: flowID})
	if err != nil {
		return nil, fmt.Errorf("list versions: %w", err)
	}
	return vs, nil
}
