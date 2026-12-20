package impact

import (
	"slices"
	"strings"
	"testing"

	"github.com/august-dev/august/runner/client"
	"github.com/august-dev/august/runner/config"
	"github.com/august-dev/august/runner/repo"
)

// flow is an approved flow called slug covering files.
func flow(slug string, smoke bool, files ...string) client.ReplayFlow {
	return client.ReplayFlow{Slug: slug, Name: slug, Smoke: smoke, CoverageFiles: files}
}

// picked is the slugs s runs, each with why, and the slugs it skips.
func picked(s Selection) (run, skipped []string) {
	for _, p := range s.Run {
		run = append(run, p.Flow.Slug+": "+p.Why)
	}
	for _, f := range s.Skipped {
		skipped = append(skipped, f.Slug)
	}
	return run, skipped
}

// app is a repository's approved flows: two with coverage, one smoke, one
// recorded before coverage was.
var app = []client.ReplayFlow{
	flow("checkout", false, "src/cart.ts", "src/pay.ts", "src/ui/button.tsx"),
	flow("profile", false, "src/profile.ts", "src/ui/button.tsx"),
	flow("sign-in", true, "src/auth.ts"),
	flow("new-flow", false),
}

func TestSelect(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		changes      []repo.Change
		smoke        []string
		run, skipped []string
		routes       []string
	}{
		"a file one flow covers": {
			changes: []repo.Change{{Path: "src/pay.ts", Status: repo.Modified}, {Path: "README.md", Status: repo.Modified}},
			run:     []string{"checkout: covers src/pay.ts", "sign-in: smoke set", "new-flow: no coverage recorded yet"},
			skipped: []string{"profile"},
		},
		"a shared file, a deleted file, a test and a new helper": {
			changes: []repo.Change{
				{Path: "src/ui/button.tsx", Status: repo.Modified},
				{Path: "src/auth.ts", Status: repo.Deleted},
				{Path: "src/ui/button.test.tsx", Status: repo.Modified},
				{Path: "src/ui/icon.tsx", Status: repo.Added},
			},
			run: []string{"checkout: covers src/ui/button.tsx", "profile: covers src/ui/button.tsx", "sign-in: covers src/auth.ts", "new-flow: no coverage recorded yet"},
		},
		"smoke from august.yml": {
			changes: []repo.Change{{Path: "docs/guide.md", Status: repo.Modified}},
			smoke:   []string{"profile"},
			run:     []string{"profile: smoke set", "sign-in: smoke set", "new-flow: no coverage recorded yet"},
			skipped: []string{"checkout"},
		},
		"a new page is a route to explore": {
			changes: []repo.Change{
				{Path: "apps/web/app/(shop)/orders/[id]/page.tsx", Status: repo.Added},
				{Path: "src/pages/settings/index.tsx", Status: repo.Added},
				{Path: "src/pages/api/hook.ts", Status: repo.Added},
			},
			run:     []string{"sign-in: smoke set", "new-flow: no coverage recorded yet"},
			skipped: []string{"checkout", "profile"},
			routes:  []string{"/orders/:id", "/settings"},
		},
	} {
		s := Select(tc.changes, app, tc.smoke)
		run, skipped := picked(s)
		if s.All || !slices.Equal(run, tc.run) || !slices.Equal(skipped, tc.skipped) || !slices.Equal(s.NewRoutes, tc.routes) {
			t.Errorf("%s: all %v (%s), run %q, skipped %q, routes %q", name, s.All, s.Reason, run, skipped, s.NewRoutes)
		}
	}
}

func TestSelectRunsEverything(t *testing.T) {
	t.Parallel()
	for _, c := range []repo.Change{
		{Path: "pnpm-lock.yaml", Status: repo.Modified},
		{Path: "apps/web/next.config.mjs", Status: repo.Modified},
		{Path: "db/migrations/0042_orders.sql", Status: repo.Added},
		{Path: "requirements-dev.txt", Status: repo.Modified},
		{Path: ".env.production", Status: repo.Added},
		{Path: "app/dashboard/layout.tsx", Status: repo.Added},
		{Path: "server/orders.go", Status: repo.Modified},
		{Path: "src/styles/global.css", Status: repo.Modified},
		{Path: "src/legacy.ts", Status: repo.Deleted},
	} {
		s := Select([]repo.Change{{Path: "src/pay.ts", Status: repo.Modified}, c}, app, nil)
		if !s.All || len(s.Run) != len(app) || len(s.Skipped) != 0 || !strings.Contains(s.Reason, c.Path) {
			t.Errorf("%s %s: all %v, reason %q, %d run", c.Status, c.Path, s.All, s.Reason, len(s.Run))
		}
	}
	s := All(app, "impact mode is off")
	if run, _ := picked(s); !s.All || len(run) != 4 || run[0] != "checkout: impact mode is off" {
		t.Errorf("All = %+v", s)
	}
}

func TestDefaultSmoke(t *testing.T) {
	t.Parallel()
	flows := []client.ReplayFlow{
		flow("a", false, "1"), flow("b", false, "1", "2", "3"), flow("c", false, "1", "2"),
		flow("d", false, "4", "5"), flow("e", false, "1", "2", "3", "4"),
	}
	run, skipped := picked(Select(nil, flows, []string{"unknown"}))
	if !slices.Equal(run, []string{"b: smoke set", "c: smoke set", "e: smoke set"}) || !slices.Equal(skipped, []string{"a", "d"}) {
		t.Errorf("run %q, skipped %q", run, skipped)
	}
}

func TestResolve(t *testing.T) {
	t.Parallel()
	files := []string{
		"apps/web/app/page.tsx", "apps/web/app/projects/[id]/page.tsx", "apps/admin/app/page.tsx",
		"apps/web/src/lib/api.ts", "packages/ui/src/button.tsx", "README.md",
	}
	got := Resolve([]string{
		"webpack://_N_E/./app/projects/[id]/page.tsx?3f2a",         // webpack, Next.js
		"turbopack:///[project]/apps/web/src/lib/api.ts",           // turbopack
		"/srv/build/packages/ui/src/button.tsx",                    // an absolute build path
		"http://localhost:3000/app/page.tsx",                       // two apps' pages share the suffix
		"webpack://_N_E/./node_modules/next/dist/client/index.js",  // a dependency
		"webpack://_N_E/../../packages/ui/node_modules/x/index.ts", // a nested dependency
		"webpack://_N_E/webpack/runtime/chunk loaded",              // the bundler's own
		"",
	}, files)
	want := []string{"apps/admin/app/page.tsx", "apps/web/app/page.tsx", "apps/web/app/projects/[id]/page.tsx", "apps/web/src/lib/api.ts", "packages/ui/src/button.tsx"}
	if !slices.Equal(got, want) {
		t.Errorf("Resolve = %q, want %q", got, want)
	}
	if got := Resolve([]string{"app/projects/%5Bid%5D/page.tsx"}, files); !slices.Equal(got, []string{"apps/web/app/projects/[id]/page.tsx"}) {
		t.Errorf("an escaped source: %q", got)
	}
}

func TestImpactEnabled(t *testing.T) {
	t.Parallel()
	off := false
	if !(config.Flows{}).ImpactEnabled() || (config.Flows{Impact: &off}).ImpactEnabled() {
		t.Error("impact mode is on unless flows.impact is false")
	}
}
