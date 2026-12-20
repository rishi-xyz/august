// Package impact is impact mode (checklist 4.5,
// .docs/03-architecture/test-agent.md#impact-mode): from the files a
// change touches and the coverage each approved flow recorded, it picks
// the flows to replay, plus the smoke set. When it cannot tell, it runs
// every flow: a flow skipped wrongly is a bug missed, a flow run needlessly
// only costs time.
//
// Coverage is the set of repository files a flow's last passing replay
// executed (Resolve turns the agent's source-map names into them). A
// changed file that no flow covers and that the rules cannot explain away
// as inert (docs, tests, CI) runs everything, so code coverage cannot see
// (server code until server coverage lands, stylesheets) is never skipped.
package impact

import (
	"cmp"
	"fmt"
	"slices"

	"github.com/august-dev/august/runner/client"
	"github.com/august-dev/august/runner/repo"
)

// DefaultSmoke is how many flows run whatever the change when neither
// august.yml (flows.smoke) nor the dashboard names a smoke set.
const DefaultSmoke = 3

// Pick is a flow to run and why it was picked.
type Pick struct {
	Flow client.ReplayFlow
	Why  string
}

// Selection is what impact mode runs.
type Selection struct {
	// All is set when every flow runs; Reason says why.
	All    bool
	Reason string
	// Run are the flows to replay, in the order given; Skipped the rest.
	Run     []Pick
	Skipped []client.ReplayFlow
	// NewRoutes are pages the change adds (URL paths, ":name" for a
	// dynamic segment): no flow can cover them yet, so they are where a
	// targeted explore starts.
	NewRoutes []string
}

// Why a flow runs.
const (
	whySmoke      = "smoke set"
	whyNoCoverage = "no coverage recorded yet"
)

// All runs every flow, for reason: impact mode is off, or the run has no
// base commit to diff against.
func All(flows []client.ReplayFlow, reason string) Selection {
	s := Selection{All: true, Reason: reason, Run: make([]Pick, len(flows))}
	for i, f := range flows {
		s.Run[i] = Pick{Flow: f, Why: reason}
	}
	return s
}

// Select picks the flows changes can affect, plus the smoke set: the
// flows marked smoke and those whose slug is in smoke (august.yml
// flows.smoke), or else the DefaultSmoke flows covering the most files. A
// flow with no coverage yet always runs.
func Select(changes []repo.Change, flows []client.ReplayFlow, smoke []string) Selection {
	why, newRoutes, all := affected(changes, flows)
	if all != "" {
		return All(flows, all)
	}
	markSmoke(flows, smoke, why)
	s := Selection{NewRoutes: newRoutes}
	for i, f := range flows {
		switch {
		case why[i] != "":
			s.Run = append(s.Run, Pick{Flow: f, Why: why[i]})
		case len(f.CoverageFiles) == 0:
			s.Run = append(s.Run, Pick{Flow: f, Why: whyNoCoverage})
		default:
			s.Skipped = append(s.Skipped, f)
		}
	}
	return s
}

// affected returns why each flow runs ("" for not affected) and the pages
// changes add, or why every flow must run.
func affected(changes []repo.Change, flows []client.ReplayFlow) (why, newRoutes []string, all string) {
	covering := map[string][]int{}
	for i, f := range flows {
		for _, file := range f.CoverageFiles {
			covering[file] = append(covering[file], i)
		}
	}
	why = make([]string, len(flows))
	for _, c := range changes {
		k := classify(c.Path)
		if c.Status == repo.Added && appSpecial.MatchString(c.Path) {
			k = global
		}
		switch {
		case k == inert:
			continue
		case k == global:
			return nil, nil, fmt.Sprintf("%s changed, which can affect every flow", c.Path)
		case len(covering[c.Path]) > 0:
			for _, i := range covering[c.Path] {
				if why[i] == "" {
					why[i] = "covers " + c.Path
				}
			}
		case c.Status == repo.Added:
			// No flow ran a new file. Existing pages reach it only through
			// files that import it, which the change modifies too; a new
			// page is somewhere to explore.
			if r, ok := route(c.Path); ok {
				newRoutes = append(newRoutes, r)
			}
		default:
			return nil, nil, fmt.Sprintf("%s changed and no flow's coverage includes it", c.Path)
		}
	}
	return why, newRoutes, ""
}

// markSmoke sets why for the smoke set's flows, unless a change already
// picked them.
func markSmoke(flows []client.ReplayFlow, smoke []string, why []string) {
	var set []int
	for i, f := range flows {
		if f.Smoke || slices.Contains(smoke, f.Slug) {
			set = append(set, i)
		}
	}
	if len(set) == 0 {
		set = broadest(flows, DefaultSmoke)
	}
	for _, i := range set {
		if why[i] == "" {
			why[i] = whySmoke
		}
	}
}

// broadest returns the indexes of the n flows that cover the most files,
// ties by slug.
func broadest(flows []client.ReplayFlow, n int) []int {
	idx := make([]int, len(flows))
	for i := range idx {
		idx[i] = i
	}
	slices.SortFunc(idx, func(a, b int) int {
		return cmp.Or(
			cmp.Compare(len(flows[b].CoverageFiles), len(flows[a].CoverageFiles)),
			cmp.Compare(flows[a].Slug, flows[b].Slug),
		)
	})
	return idx[:min(n, len(idx))]
}
