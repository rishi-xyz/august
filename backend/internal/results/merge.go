package results

import (
	"slices"

	"github.com/august-dev/august/backend/internal/store"
)

// merge dedupes a run's findings: one per fingerprint, in the order each
// fingerprint first appears. The most severe report of a fingerprint wins
// (the first on a tie); it gains the others' evidence, and their replays
// add up, capped at maxReplays.
func merge(findings []Finding) []Finding {
	var out []Finding
	at := map[string]int{}
	for _, f := range findings {
		i, seen := at[f.Fingerprint]
		if !seen {
			at[f.Fingerprint] = len(out)
			out = append(out, f)
			continue
		}
		kept := out[i]
		if store.CompareSeverity(f.Severity, kept.Severity) < 0 {
			kept, f = f, kept
		}
		kept.Evidence = union(kept.Evidence, f.Evidence)
		kept.Reproduction = addReplays(kept.Reproduction, f.Reproduction)
		out[i] = kept
	}
	return out
}

// union returns a with b's elements that a lacks appended, in a new slice.
func union[T comparable](a, b []T) []T {
	out := slices.Clone(a)
	for _, v := range b {
		if !slices.Contains(out, v) {
			out = append(out, v)
		}
	}
	return out
}

// addReplays sums two reproductions, either of which may be nil.
func addReplays(a, b *Reproduction) *Reproduction {
	if a == nil || b == nil {
		if a == nil {
			return b
		}
		return a
	}
	attempts := min(a.Attempts+b.Attempts, maxReplays)
	return &Reproduction{Attempts: attempts, Failures: min(a.Failures+b.Failures, attempts)}
}
