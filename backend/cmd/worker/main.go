// Command worker runs August's background jobs (River) until stopped.
// Job handlers arrive in checklist task 2.6; for now it serves only the ops
// endpoints (liveness, readiness, metrics) and stops cleanly.
package main

import (
	"context"
	"os"

	"github.com/august-dev/august/backend/internal/app"
)

func main() {
	os.Exit(app.Main("worker", work))
}

// work blocks until ctx is canceled.
func work(ctx context.Context, _ app.Deps) error {
	<-ctx.Done()
	return nil
}
