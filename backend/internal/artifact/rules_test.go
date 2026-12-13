package artifact

import (
	"testing"

	"github.com/august-dev/august/backend/internal/store"
)

// TestEveryKindHasARule keeps rules in step with the artifact_kind enum.
func TestEveryKindHasARule(t *testing.T) {
	t.Parallel()
	for _, k := range store.AllArtifactKindValues() {
		if r, ok := rules[k]; !ok || len(r.types) == 0 || r.maxBytes <= 0 {
			t.Errorf("kind %s has no complete rule", k)
		}
	}
	if len(rules) != len(store.AllArtifactKindValues()) {
		t.Errorf("rules has %d kinds, the enum %d", len(rules), len(store.AllArtifactKindValues()))
	}
	for k, r := range rules {
		for _, ct := range r.types {
			if r.inline && ct == "text/html" {
				t.Errorf("kind %s renders HTML inline", k)
			}
		}
	}
}
