package testutil

import (
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"time"
)

// FakeCheckRun is a Check Run as the fake GitHub stores it.
type FakeCheckRun struct {
	ID          int64      `json:"id"`
	Repo        string     `json:"-"`
	Name        string     `json:"name"`
	HeadSHA     string     `json:"head_sha"`
	ExternalID  string     `json:"external_id"`
	DetailsURL  string     `json:"details_url"`
	Status      string     `json:"status"`
	Conclusion  string     `json:"conclusion"`
	StartedAt   *time.Time `json:"started_at"`
	CompletedAt *time.Time `json:"completed_at"`
	Output      *struct {
		Title       string            `json:"title"`
		Summary     string            `json:"summary"`
		Annotations []json.RawMessage `json:"annotations"`
	} `json:"output"`
	// Updates counts PATCHes.
	Updates int `json:"-"`
}

// FakeComment is an issue or pull request comment.
type FakeComment struct {
	ID     int64
	Repo   string
	Number int
	Body   string
}

// CheckRuns returns copies of the Check Runs on repo, oldest first.
func (g *FakeGitHub) CheckRuns(repo string) []FakeCheckRun {
	g.mu.Lock()
	defer g.mu.Unlock()
	var out []FakeCheckRun
	for _, c := range g.checkRuns {
		if c.Repo == repo {
			out = append(out, *c)
		}
	}
	slices.SortFunc(out, func(a, b FakeCheckRun) int { return int(a.ID - b.ID) })
	return out
}

// Comments returns copies of the comments on repo's issue or PR number.
func (g *FakeGitHub) Comments(repo string, number int) []FakeComment {
	g.mu.Lock()
	defer g.mu.Unlock()
	var out []FakeComment
	for _, c := range g.comments {
		if c.Repo == repo && c.Number == number {
			out = append(out, *c)
		}
	}
	slices.SortFunc(out, func(a, b FakeComment) int { return int(a.ID - b.ID) })
	return out
}

// DeleteComment plays a person deleting a comment.
func (g *FakeGitHub) DeleteComment(id int64) {
	g.mu.Lock()
	defer g.mu.Unlock()
	delete(g.comments, id)
}

// nextID returns a fresh object ID; the caller holds g.mu.
func (g *FakeGitHub) nextID() int64 {
	g.lastID++
	return 1000 + g.lastID
}

// checkRunValid applies GitHub's rules for a Check Run's state and output.
func checkRunValid(c *FakeCheckRun) error {
	if (c.Status == "completed") != (c.Conclusion != "") {
		return fmt.Errorf("status %q with conclusion %q", c.Status, c.Conclusion)
	}
	if c.Output != nil && (c.Output.Title == "" || c.Output.Summary == "" || len(c.Output.Annotations) > 50) {
		return fmt.Errorf("output needs a title and summary and at most 50 annotations")
	}
	return nil
}

func (g *FakeGitHub) createCheckRun(w http.ResponseWriter, r *http.Request, repo FakeRepo) {
	c := &FakeCheckRun{Status: "queued"}
	if json.NewDecoder(r.Body).Decode(c) != nil || c.Name == "" || len(c.HeadSHA) != 40 {
		http.Error(w, "name and head_sha are required", http.StatusUnprocessableEntity)
		return
	}
	if err := checkRunValid(c); err != nil {
		http.Error(w, err.Error(), http.StatusUnprocessableEntity)
		return
	}
	c.ID, c.Repo = g.nextID(), repo.FullName
	g.checkRuns[c.ID] = c
	w.WriteHeader(http.StatusCreated)
	writeJSON(w, c)
}

func (g *FakeGitHub) updateCheckRun(w http.ResponseWriter, r *http.Request, repo FakeRepo) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	old, ok := g.checkRuns[id]
	if !ok || old.Repo != repo.FullName {
		http.NotFound(w, r)
		return
	}
	c := *old
	c.Conclusion, c.CompletedAt = "", nil // sent again with every completed update
	if json.NewDecoder(r.Body).Decode(&c) != nil || c.HeadSHA != old.HeadSHA {
		http.Error(w, "bad update", http.StatusUnprocessableEntity)
		return
	}
	if err := checkRunValid(&c); err != nil {
		http.Error(w, err.Error(), http.StatusUnprocessableEntity)
		return
	}
	c.Updates++
	g.checkRuns[id] = &c
	writeJSON(w, c)
}

func (g *FakeGitHub) createComment(w http.ResponseWriter, r *http.Request, repo FakeRepo) {
	n, err := strconv.Atoi(r.PathValue("number"))
	var in struct{ Body string }
	if err != nil || json.NewDecoder(r.Body).Decode(&in) != nil || in.Body == "" {
		http.Error(w, "bad comment", http.StatusUnprocessableEntity)
		return
	}
	c := &FakeComment{ID: g.nextID(), Repo: repo.FullName, Number: n, Body: in.Body}
	g.comments[c.ID] = c
	w.WriteHeader(http.StatusCreated)
	writeJSON(w, map[string]any{"id": c.ID, "body": c.Body})
}

func (g *FakeGitHub) updateComment(w http.ResponseWriter, r *http.Request, repo FakeRepo) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	c, ok := g.comments[id]
	var in struct{ Body string }
	if !ok || c.Repo != repo.FullName {
		http.NotFound(w, r)
		return
	}
	if json.NewDecoder(r.Body).Decode(&in) != nil || in.Body == "" {
		http.Error(w, "bad comment", http.StatusUnprocessableEntity)
		return
	}
	c.Body = in.Body
	writeJSON(w, map[string]any{"id": c.ID, "body": c.Body})
}
