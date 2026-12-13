package githubapp

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/august-dev/august/backend/internal/github"
	"github.com/august-dev/august/backend/internal/orchestrator"
	"github.com/august-dev/august/backend/internal/store"
)

// TestTablesCoverEnums keeps the reporting tables in step with the enums.
func TestTablesCoverEnums(t *testing.T) {
	t.Parallel()
	for _, s := range store.AllRunStatusValues() {
		st, ok := checkStates[s]
		if !ok || st.title == "" {
			t.Errorf("run status %s has no check state", s)
		}
		if (st.status == "completed") != orchestrator.Finished(s) || (st.conclusion != "") != orchestrator.Finished(s) {
			t.Errorf("run status %s: check state %+v disagrees with the state machine", s, st)
		}
	}
	for _, s := range store.AllSeverityValues() {
		if annotationLevels[s] == "" {
			t.Errorf("severity %s has no annotation level", s)
		}
	}
}

func TestSummaryLimits(t *testing.T) {
	t.Parallel()
	start := time.Date(2026, 12, 13, 10, 0, 0, 0, time.UTC)
	end := start.Add(4*time.Minute + 12*time.Second)
	var findings []store.Finding
	for i := range 60 {
		findings = append(findings, store.Finding{
			Severity: store.SeverityMedium, Kind: store.FindingKindQuality, Title: fmt.Sprintf("issue %d %s", i, strings.Repeat("x", 200)),
			Location: []byte(fmt.Sprintf(`{"file":"a.go","line":%d}`, i+1)),
		})
	}
	s := summary{
		run:      store.Run{ID: uuid.New(), HeadSha: strings.Repeat("a", 40), Status: store.RunStatusFailed, StartedAt: &start, FinishedAt: &end},
		findings: findings,
	}
	cr := s.checkRun()
	if n := len(cr.Output.Annotations); n != github.MaxAnnotations {
		t.Errorf("%d annotations, want %d", n, github.MaxAnnotations)
	}
	md := cr.Output.Summary
	for _, want := range []string{"Commit `aaaaaaa` · took 4m12s", "60 findings: 60 medium.", "- and 55 more", "…`"} {
		if !strings.Contains(md, want) {
			t.Errorf("summary lacks %q:\n%s", want, md)
		}
	}
	if strings.Contains(md, "View the run") {
		t.Error("a run link without a dashboard URL")
	}
	if got := codeSpan(" \n "); got != "`(untitled)`" {
		t.Errorf("codeSpan(blank) = %s", got)
	}
}
