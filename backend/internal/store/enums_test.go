package store_test

import (
	"slices"
	"testing"

	"github.com/august-dev/august/backend/internal/store"

	"github.com/august-dev/august/runner/apitest"
)

// TestEnumsMatchOpenAPI keeps Postgres enum types and the OpenAPI contract in
// step (rule R2): a value added to one must be added to the other. Add a row
// here whenever an enum exists in both places.
func TestEnumsMatchOpenAPI(t *testing.T) {
	t.Parallel()
	tests := []struct {
		schema string
		db     []string
	}{
		{"RunStatus", values(store.AllRunStatusValues())},
		{"Phase", values(store.AllPhaseValues())},
		{"PhaseStatus", values(store.AllPhaseStatusValues())},
		{"FindingKind", values(store.AllFindingKindValues())},
		{"Severity", values(store.AllSeverityValues())},
		{"FindingStatus", values(store.AllFindingStatusValues())},
		{"MemberRole", values(store.AllMemberRoleValues())},
		{"OrgPlan", values(store.AllOrgPlanValues())},
		{"RunTrigger", values(store.AllRunTriggerValues())},
		{"RunMode", values(store.AllRunModeValues())},
		{"ArtifactKind", values(store.AllArtifactKindValues())},
		{"LLMPurpose", values(store.AllLlmPurposeValues())},
		{"FlowOrigin", values(store.AllFlowOriginValues())},
		{"FlowVersionStatus", values(store.AllFlowVersionStatusValues())},
		{"FlowRunMode", values(store.AllFlowRunModeValues())},
		{"FlowRunStatus", values(store.AllFlowRunStatusValues())},
		{"StepStatus", values(store.AllStepStatusValues())},
		{"SetupStatus", values(store.AllSetupStatusValues())},
		{"SetupSource", values(store.AllSetupSourceValues())},
		{"APITokenScope", values(store.AllApiTokenScopeValues())},
	}
	for _, tt := range tests {
		t.Run(tt.schema, func(t *testing.T) {
			t.Parallel()
			// Order matters too: the DB sorts by enum order (e.g. severity).
			if api := apitest.Enum(t, tt.schema); !slices.Equal(api, tt.db) {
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
