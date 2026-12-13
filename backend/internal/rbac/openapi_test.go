package rbac_test

import (
	"slices"
	"testing"

	"github.com/august-dev/august/backend/internal/rbac"
	"github.com/august-dev/august/backend/internal/testutil"
)

// TestCapabilitiesMatchOpenAPI keeps rbac's capabilities and the Capability
// enum the dashboard reads in step (rule R2).
func TestCapabilitiesMatchOpenAPI(t *testing.T) {
	t.Parallel()
	var got []string
	for _, c := range rbac.All() {
		got = append(got, string(c))
	}
	if want := testutil.OpenAPIEnum(t, "Capability"); !slices.Equal(got, want) {
		t.Errorf("rbac.All() = %v, OpenAPI Capability = %v", got, want)
	}
}
