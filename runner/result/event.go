package result

import "github.com/august-dev/august/runner/client"

// Event is a finished phase's status, with counts as its summary.
func Event(phase client.Phase, status client.PhaseStatus, counts map[string]int) client.RunnerEvent {
	summary := make(map[string]any, len(counts))
	for k, v := range counts {
		summary[k] = v
	}
	return client.RunnerEvent{Phase: phase, Status: status, Summary: &summary}
}
