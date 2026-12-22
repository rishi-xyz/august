package triage

import (
	"encoding/json"
	"path"
	"slices"
	"strings"

	"github.com/google/uuid"

	"github.com/august-dev/august/backend/internal/store"
)

// verdict is triage's decision on one finding.
type verdict struct {
	kind       store.FindingKind
	severity   store.Severity
	isNew      bool
	suppressed *uuid.UUID // the suppression that hides it
	status     store.FindingStatus
}

// decide applies the triage rules to a stored finding, given what earlier
// runs of the repository say about its fingerprint. Applying it again to its own
// result changes nothing, so a retried job is safe.
func decide(f store.Finding, past store.FingerprintHistoryRow, sups []store.Suppression) verdict {
	v := verdict{kind: f.Kind, isNew: !past.InBaseline, status: store.FindingStatusOpen}
	if past.Acknowledged {
		v.status = store.FindingStatusAcknowledged
	}
	if notReproduced(f) {
		v.kind = store.FindingKindFlaky
	}
	v.severity = normalize(v.kind, f.Severity)
	if s := suppressing(f, sups); s != nil {
		v.suppressed, v.status = &s.ID, store.FindingStatusNotABug
	}
	return v
}

// notReproduced is a bug the runner replayed without it failing again:
// reproduce before report makes it flaky. A bug never replayed keeps its
// kind (the runner reports no replays yet; test-phases.md#triage-rules).
func notReproduced(f store.Finding) bool {
	return f.Kind == store.FindingKindBug && f.ReproAttempts != nil && *f.ReproAttempts > 0 &&
		f.ReproFailures != nil && *f.ReproFailures == 0
}

// severityCeilings caps each kind's severity: a blocker always tops the
// list, flaky and quality findings never fail a run so they are not shown
// as urgent, and info is info.
var severityCeilings = map[store.FindingKind]store.Severity{
	store.FindingKindFlaky:   store.SeverityLow,
	store.FindingKindQuality: store.SeverityMedium,
	store.FindingKindInfo:    store.SeverityInfo,
}

// normalize returns the severity a finding of kind is shown with.
func normalize(kind store.FindingKind, s store.Severity) store.Severity {
	if kind == store.FindingKindBlocker {
		return store.SeverityCritical
	}
	if ceiling, ok := severityCeilings[kind]; ok {
		return s.AtMost(ceiling)
	}
	return s
}

// failingKinds are the kinds that can fail a run (test-phases.md rule 4).
var failingKinds = []store.FindingKind{store.FindingKindBlocker, store.FindingKindBug, store.FindingKindSecurity}

// failingKind reports whether a finding of kind k can fail a run.
func failingKind(k store.FindingKind) bool { return slices.Contains(failingKinds, k) }

// fails reports whether a triaged finding fails its run: a problem still
// (acknowledging one does not make it pass, only "not a bug" does), new, of a failing kind and at least as severe as failOn.
func fails(f store.Finding, failOn store.Severity) bool {
	unresolved := f.Status == store.FindingStatusOpen || f.Status == store.FindingStatusAcknowledged
	return unresolved && f.IsNew && failingKind(f.Kind) && f.Severity.AtLeast(failOn)
}

// location is the part of a finding's location suppressions match on.
type location struct {
	File   string     `json:"file"`
	FlowID *uuid.UUID `json:"flow_id"`
}

// suppressing returns the first suppression that hides f, or nil.
func suppressing(f store.Finding, sups []store.Suppression) *store.Suppression {
	var loc location
	_ = json.Unmarshal(f.Location, &loc) // the API wrote it; a bad one just matches nothing
	for i, s := range sups {
		if (s.RepoID == nil || *s.RepoID == f.RepoID) && matches(s, f.Fingerprint, loc) {
			return &sups[i]
		}
	}
	return nil
}

// matches reports whether s's scope covers a finding.
func matches(s store.Suppression, fingerprint string, loc location) bool {
	switch s.Scope {
	case store.SuppressionScopeFingerprint:
		return s.Fingerprint != nil && *s.Fingerprint == fingerprint
	case store.SuppressionScopeFlow:
		return s.FlowID != nil && loc.FlowID != nil && *s.FlowID == *loc.FlowID
	case store.SuppressionScopePath:
		return s.PathGlob != nil && loc.File != "" && globMatch(*s.PathGlob, loc.File)
	}
	return false
}

// globMatch matches a slash-separated file path against a glob: each
// segment as path.Match does, and a "**" segment for any number of
// segments, so "web/**/*.ts" covers web/a.ts and web/a/b.ts.
func globMatch(glob, name string) bool {
	return matchSegments(strings.Split(glob, "/"), strings.Split(strings.TrimPrefix(name, "./"), "/"))
}

func matchSegments(glob, name []string) bool {
	for len(glob) > 0 {
		if glob[0] == "**" {
			for i := range len(name) + 1 {
				if matchSegments(glob[1:], name[i:]) {
					return true
				}
			}
			return false
		}
		if len(name) == 0 {
			return false
		}
		if ok, err := path.Match(glob[0], name[0]); err != nil || !ok {
			return false
		}
		glob, name = glob[1:], name[1:]
	}
	return len(name) == 0
}
