package launch

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/moby/moby/client"

	"github.com/august-dev/august/backend/internal/config"
	"github.com/august-dev/august/backend/internal/store"
	runner "github.com/august-dev/august/runner/client"
	"github.com/august-dev/august/runner/sandbox/docker/dockertest"
)

// TestLaunch starts a run's job twice, as a retry after a crash does: the
// second job, with the new token, fetches the run's config, cannot clone
// (a file:// URL is refused outside tests) and reports that blocker.
func TestLaunch(t *testing.T) {
	t.Parallel()
	run := store.Run{ID: uuid.New()}
	results := make(chan runner.RunnerResults, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer second" {
			http.Error(w, "replaced token", http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.HasSuffix(r.URL.Path, "/config"):
			_ = json.NewEncoder(w).Encode(runner.RunnerConfig{
				Repo: "acme/shop", CloneUrl: "file:///nowhere", Secrets: map[string]string{},
				Run: runner.Run{Id: run.ID, Branch: "main", HeadSha: strings.Repeat("a", 40), Trigger: runner.RunTriggerPush},
			})
		case strings.HasSuffix(r.URL.Path, "/events"):
			w.WriteHeader(http.StatusNoContent)
		case strings.HasSuffix(r.URL.Path, "/results"):
			var res runner.RunnerResults
			_ = json.NewDecoder(r.Body).Decode(&res)
			results <- res
			_ = json.NewEncoder(w).Encode(runner.RunnerOutcome{Status: runner.RunStatusBlocked, Findings: 1, NewFindings: 1})
		default:
			http.Error(w, "unexpected", http.StatusNotFound)
		}
	}))
	t.Cleanup(srv.Close)

	d, err := New(t.Context(), config.Launcher{
		JobImage: dockertest.JobImage(t), RunnerImage: "august-runner:unused", AgentImage: "august-agent:unused",
		APIURL: srv.URL, Network: "host", // the test API is on this host's loopback
	}, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = d.api.ContainerRemove(t.Context(), Name(run), client.ContainerRemoveOptions{Force: true})
		_ = d.Close()
	})
	for _, tok := range []string{"first", "second"} {
		if err := d.Launch(t.Context(), run, tok); err != nil {
			t.Fatalf("Launch with the %s token: %v", tok, err)
		}
	}
	select {
	case res := <-results:
		if len(res.Findings) != 1 || res.Findings[0].Kind != runner.FindingKindBlocker || res.Findings[0].Detail == nil || !strings.Contains(*res.Findings[0].Detail, "https://") {
			t.Errorf("results = %+v; want the clone blocker", res)
		}
	case <-time.After(2 * time.Minute):
		t.Fatal("the job sent no results")
	}
}
