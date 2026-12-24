package result

// ControlOutcome is how trying a control went.
type ControlOutcome string

// How trying a control went. NoEffect is not a failure: a button may only
// copy text, or change something the page does not show.
const (
	ControlWorked   ControlOutcome = "worked"
	ControlNoEffect ControlOutcome = "no_effect"
	ControlFailed   ControlOutcome = "failed"
	ControlSkipped  ControlOutcome = "skipped"
)

// Valid reports whether o is a known outcome.
func (o ControlOutcome) Valid() bool {
	switch o {
	case ControlWorked, ControlNoEffect, ControlFailed, ControlSkipped:
		return true
	}
	return false
}

// Tried counts the controls of cs that were tried.
func Tried(cs []Control) int {
	n := 0
	for _, c := range cs {
		if c.Outcome != ControlSkipped {
			n++
		}
	}
	return n
}

// Control is one link, button or field of the app, tried by the crawl
// (agent/src/crawl/crawl.ts ControlResult).
type Control struct {
	Name string `json:"name"`
	Role string `json:"role"`
	// Page is the path it is on, IDs in it as ":id".
	Page    string         `json:"page"`
	Outcome ControlOutcome `json:"outcome"`
	// Note says why it failed or was skipped.
	Note string `json:"note,omitempty"`
}
