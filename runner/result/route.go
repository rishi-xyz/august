package result

// RouteOutcome is how checking a backend route went.
type RouteOutcome string

// How checking a route went.
const (
	RouteHeld    RouteOutcome = "held"
	RouteFailed  RouteOutcome = "failed"
	RouteSkipped RouteOutcome = "skipped"
)

// Valid reports whether o is a known outcome.
func (o RouteOutcome) Valid() bool {
	switch o {
	case RouteHeld, RouteFailed, RouteSkipped:
		return true
	}
	return false
}

// Route is one request route or Socket.IO message of the app's backend,
// checked with bad input and without credentials (agent/src/api/check.ts
// RouteResult).
type Route struct {
	// Route is "POST /api/orders/:id", or a message's name.
	Route string `json:"route"`
	// Kind is "request" or "message".
	Kind string `json:"kind"`
	// Tried is how many requests or messages were sent.
	Tried   int          `json:"tried"`
	Outcome RouteOutcome `json:"outcome"`
	// Note says why it was skipped, or what is worth knowing.
	Note string `json:"note,omitempty"`
}
