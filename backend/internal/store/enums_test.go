package store_test

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"go.yaml.in/yaml/v3"

	"github.com/august-dev/august/backend/internal/store"
)

// TestEnumsMatchOpenAPI keeps Postgres enum types and the OpenAPI contract in
// step (rule R2): a value added to one must be added to the other. Add a row
// here whenever an enum exists in both places.
func TestEnumsMatchOpenAPI(t *testing.T) {
	t.Parallel()
	b, err := os.ReadFile(filepath.Join("..", "..", "..", "api", "openapi.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	var spec struct {
		Components struct {
			Schemas map[string]struct {
				Enum []string `yaml:"enum"`
			} `yaml:"schemas"`
		} `yaml:"components"`
	}
	if err := yaml.Unmarshal(b, &spec); err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		schema string
		db     []string
	}{
		{"RunStatus", values(store.AllRunStatusValues())},
		{"Phase", values(store.AllPhaseValues())},
		{"FindingKind", values(store.AllFindingKindValues())},
		{"Severity", values(store.AllSeverityValues())},
		{"FindingStatus", values(store.AllFindingStatusValues())},
		{"MemberRole", values(store.AllMemberRoleValues())},
	}
	for _, tt := range tests {
		t.Run(tt.schema, func(t *testing.T) {
			t.Parallel()
			api := spec.Components.Schemas[tt.schema].Enum
			if len(api) == 0 {
				t.Fatalf("OpenAPI schema %s has no enum", tt.schema)
			}
			// Order matters too: the DB sorts by enum order (e.g. severity).
			if !slices.Equal(api, tt.db) {
				t.Errorf("OpenAPI %s = %v, Postgres = %v", tt.schema, api, tt.db)
			}
		})
	}
}

func values[T ~string](vs []T) []string {
	out := make([]string, len(vs))
	for i, v := range vs {
		out[i] = string(v)
	}
	return out
}
