package result

import (
	"slices"
	"testing"

	"github.com/august-dev/august/runner/apitest"
	"github.com/august-dev/august/runner/client"
)

func TestSeveritiesMatchOpenAPI(t *testing.T) {
	t.Parallel()
	var got []string
	for _, s := range Severities() {
		got = append(got, string(s))
	}
	if want := apitest.Enum(t, "Severity"); !slices.Equal(got, want) {
		t.Errorf("Severities() = %v, OpenAPI Severity = %v", got, want)
	}
}

func TestAtLeast(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		s, minimum client.Severity
		want       bool
	}{
		{client.SeverityCritical, client.SeverityHigh, true},
		{client.SeverityHigh, client.SeverityHigh, true},
		{client.SeverityMedium, client.SeverityHigh, false},
		{client.SeverityInfo, client.SeverityInfo, true},
		{client.SeverityHigh, client.SeverityCritical, false},
	} {
		if got := AtLeast(tt.s, tt.minimum); got != tt.want {
			t.Errorf("AtLeast(%s, %s) = %v", tt.s, tt.minimum, got)
		}
	}
}

func TestRunStatus(t *testing.T) {
	t.Parallel()
	finding := func(kind client.FindingKind, s client.Severity) Finding {
		return Finding{NewFinding: client.NewFinding{Kind: kind, Severity: s}}
	}
	medium, high := finding(client.FindingKindBug, client.SeverityMedium), finding(client.FindingKindBug, client.SeverityHigh)
	for _, tt := range []struct {
		name string
		run  Run
		want client.RunStatus
	}{
		{"nothing found", Run{}, client.RunStatusPassed},
		{"below the default high", Run{Findings: []Finding{medium}}, client.RunStatusPassed},
		{"at the default high", Run{Findings: []Finding{medium, high}}, client.RunStatusFailed},
		{"fail_on medium", Run{Findings: []Finding{medium}, FailOn: client.SeverityMedium}, client.RunStatusFailed},
		{"fail_on critical", Run{Findings: []Finding{high}, FailOn: client.SeverityCritical}, client.RunStatusPassed},
		{"blocker", Run{Findings: []Finding{high, finding(client.FindingKindBlocker, client.SeverityLow)}}, client.RunStatusBlocked},
	} {
		if got := tt.run.Status(); got != tt.want {
			t.Errorf("%s: %s, want %s", tt.name, got, tt.want)
		}
	}
}
