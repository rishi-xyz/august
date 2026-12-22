package triage

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/august-dev/august/backend/internal/store"
)

// Errors of Decide.
var (
	// ErrInvalid is a decision that cannot be applied as sent.
	ErrInvalid = errors.New("invalid decision")
	// ErrNoFinding is a finding the org does not have.
	ErrNoFinding = errors.New("no such finding")
	// ErrRunGoing is a finding of a run that has not finished: triage would
	// overwrite the decision.
	ErrRunGoing = errors.New("the finding's run has not finished")
)

// Limits on one decision, as api/openapi.yaml states them.
const (
	maxDecided = 100
	maxReason  = 1000
)

// Scope is how far "not a bug" reaches.
type Scope string

// Scopes. The values match TriageScope in api/openapi.yaml.
const (
	// ScopeRun covers the finding in its own run only.
	ScopeRun Scope = "run"
	// ScopeFinding covers the same finding in every run of the repository.
	ScopeFinding Scope = "finding"
	// ScopeFlow covers everything found in the finding's flow.
	ScopeFlow Scope = "flow"
)

// Decision is what a person decided about findings.
type Decision struct {
	OrgID, UserID uuid.UUID
	Findings      []uuid.UUID
	// Status is open (undo), acknowledged or not_a_bug.
	Status store.FindingStatus
	// Scope and Reason belong to not_a_bug; a lasting scope needs a reason.
	Scope  Scope
	Reason string
}

// check reports what is wrong with d, as an ErrInvalid.
func (d Decision) check() error {
	if len(d.Findings) == 0 || len(d.Findings) > maxDecided {
		return fmt.Errorf("%w: choose 1 to %d findings", ErrInvalid, maxDecided)
	}
	switch d.Status {
	case store.FindingStatusOpen, store.FindingStatusAcknowledged:
		if d.Scope != "" {
			return fmt.Errorf("%w: only not_a_bug has a scope", ErrInvalid)
		}
		return nil
	case store.FindingStatusNotABug:
	default:
		return fmt.Errorf("%w: status must be open, acknowledged or not_a_bug", ErrInvalid)
	}
	switch d.Scope {
	case ScopeRun:
		return nil
	case ScopeFinding, ScopeFlow:
		if d.Reason == "" || utf8.RuneCountInString(d.Reason) > maxReason || strings.ContainsRune(d.Reason, 0) {
			return fmt.Errorf("%w: hiding a finding in later runs needs a reason of at most %d characters", ErrInvalid, maxReason)
		}
		return nil
	}
	return fmt.Errorf("%w: not_a_bug needs a scope: run, finding or flow", ErrInvalid)
}

// Decide applies a person's decision to findings, all or none. It never
// changes how a finished run concluded: later runs follow the decision.
func Decide(ctx context.Context, db *store.Store, d Decision) error {
	d.Reason = strings.TrimSpace(d.Reason)
	if err := d.check(); err != nil {
		return err
	}
	// One order for everyone, so two decisions cannot deadlock on the rows.
	ids := slices.Clone(d.Findings)
	slices.SortFunc(ids, func(a, b uuid.UUID) int { return strings.Compare(a.String(), b.String()) })
	return db.WithTx(ctx, func(tx *store.Tx) error {
		for _, id := range slices.Compact(ids) {
			row, err := tx.LockFinding(ctx, store.LockFindingParams{OrgID: d.OrgID, ID: id})
			if errors.Is(err, store.ErrNotFound) {
				return ErrNoFinding
			}
			if err != nil {
				return fmt.Errorf("load finding %s: %w", id, err)
			}
			if !row.RunFinished {
				return ErrRunGoing
			}
			if err := d.apply(ctx, tx, row.Finding); err != nil {
				return err
			}
		}
		return nil
	})
}

// apply decides one finding.
func (d Decision) apply(ctx context.Context, tx *store.Tx, f store.Finding) error {
	if d.Status == store.FindingStatusNotABug {
		if f.SuppressionID != nil {
			return nil // hidden already, perhaps by this decision's previous finding
		}
		return d.hide(ctx, tx, f)
	}
	if f.SuppressionID != nil {
		if err := lift(ctx, tx, f.OrgID, *f.SuppressionID); err != nil {
			return err
		}
	}
	if err := tx.SetProblemStatus(ctx, store.SetProblemStatusParams{
		OrgID: f.OrgID, RepoID: f.RepoID, Fingerprint: f.Fingerprint, ID: f.ID, Status: d.Status,
	}); err != nil {
		return fmt.Errorf("set status of %s: %w", f.ID, err)
	}
	return nil
}

// lift removes a suppression and shows everything it hid again.
func lift(ctx context.Context, tx *store.Tx, orgID, id uuid.UUID) error {
	if err := tx.ReopenSuppressed(ctx, store.ReopenSuppressedParams{OrgID: orgID, SuppressionID: id}); err != nil {
		return fmt.Errorf("reopen suppressed findings: %w", err)
	}
	if err := tx.DeleteSuppression(ctx, store.DeleteSuppressionParams{OrgID: orgID, ID: id}); err != nil {
		return fmt.Errorf("delete suppression: %w", err)
	}
	return nil
}

// hide marks f not a bug: in its run only, or with a suppression that also
// covers the repository's other runs, earlier and later.
func (d Decision) hide(ctx context.Context, tx *store.Tx, f store.Finding) error {
	if d.Scope == ScopeRun {
		if err := tx.SetFindingStatus(ctx, store.SetFindingStatusParams{OrgID: f.OrgID, ID: f.ID, Status: d.Status}); err != nil {
			return fmt.Errorf("set status of %s: %w", f.ID, err)
		}
		return nil
	}
	p := store.CreateSuppressionParams{OrgID: f.OrgID, RepoID: &f.RepoID, Reason: d.Reason, CreatedBy: &d.UserID}
	if d.Scope == ScopeFinding {
		p.Scope, p.Fingerprint = store.SuppressionScopeFingerprint, &f.Fingerprint
	} else {
		flowID, err := flowOf(ctx, tx, f)
		if err != nil {
			return err
		}
		p.Scope, p.FlowID = store.SuppressionScopeFlow, &flowID
	}
	s, err := tx.CreateSuppression(ctx, p)
	if err != nil {
		return fmt.Errorf("create suppression: %w", err)
	}
	if err := tx.HideFindings(ctx, store.HideFindingsParams{
		OrgID: f.OrgID, RepoID: f.RepoID, SuppressionID: s.ID, Fingerprint: s.Fingerprint, FlowID: s.FlowID,
	}); err != nil {
		return fmt.Errorf("hide findings: %w", err)
	}
	return nil
}

// flowOf returns the flow f was found in. The runner reported it, so it
// must be a flow of f's repository.
func flowOf(ctx context.Context, tx *store.Tx, f store.Finding) (uuid.UUID, error) {
	var loc location
	_ = json.Unmarshal(f.Location, &loc) // the API wrote it; a bad one just has no flow
	if loc.FlowID == nil {
		return uuid.Nil, fmt.Errorf("%w: %q was not found in a flow", ErrInvalid, f.Title)
	}
	flow, err := tx.GetFlow(ctx, store.GetFlowParams{OrgID: f.OrgID, ID: *loc.FlowID})
	if errors.Is(err, store.ErrNotFound) || err == nil && flow.RepoID != f.RepoID {
		return uuid.Nil, fmt.Errorf("%w: the flow of %q no longer exists", ErrInvalid, f.Title)
	}
	if err != nil {
		return uuid.Nil, fmt.Errorf("load flow: %w", err)
	}
	return flow.ID, nil
}
