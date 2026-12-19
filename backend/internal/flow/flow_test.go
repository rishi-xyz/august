package flow_test

import (
	"regexp"
	"strings"
	"testing"

	"github.com/august-dev/august/backend/internal/flow"
)

// slugRule is the flows.slug CHECK constraint (00001_core.sql).
var slugRule = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]*[a-z0-9])?$`)

func TestSlug(t *testing.T) {
	t.Parallel()
	for name, want := range map[string]string{
		"Sign up":                       "sign-up",
		"  Sign up → create project!  ": "sign-up-create-project",
		"Créer un projet":               "cr-er-un-projet",
		"--":                            "flow",
		"":                              "flow",
		strings.Repeat("ab ", 40):       strings.TrimSuffix(strings.Repeat("ab-", 20), "-"),
	} {
		got := flow.Slug(name)
		if got != want || !slugRule.MatchString(got) || len(got) > 60 {
			t.Errorf("Slug(%q) = %q, want %q", name, got, want)
		}
	}
}
