package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/august-dev/august/backend/internal/httpx"
	"github.com/august-dev/august/backend/internal/orchestrator"
	"github.com/august-dev/august/backend/internal/store"
)

// Run event streams. Each open stream asks the database for the run's
// version every streamPoll: one small indexed query, which works with any
// number of API processes and needs no listener connection.
const (
	streamPoll = time.Second
	// streamPing keeps proxies from closing a quiet stream (Next.js gives up after 30 s).
	streamPing = 15 * time.Second
	// streamMax ends a stream; the browser reconnects, which checks the
	// session and membership again.
	streamMax = 5 * time.Minute
	// streamWrite bounds one write, so a stalled client is dropped.
	streamWrite = 10 * time.Second
	// maxStreams bounds the open streams of one process, give or take a race.
	maxStreams = 1000
)

// eventStream is a response that writes itself for as long as it lasts.
type eventStream func(w http.ResponseWriter)

// VisitStreamRunEventsResponse writes the stream. It never returns an
// error: the headers are sent, so there is no other response to give.
func (s eventStream) VisitStreamRunEventsResponse(w http.ResponseWriter) error {
	s(w)
	return nil
}

// StreamRunEvents sends an event whenever the run changes, until it finishes.
func (s *Server) StreamRunEvents(ctx context.Context, req StreamRunEventsRequestObject) (StreamRunEventsResponseObject, error) {
	a, err := access(ctx)
	if err != nil {
		return nil, err
	}
	if s.streams.Load() >= maxStreams {
		return nil, problem(http.StatusServiceUnavailable, "too many open event streams")
	}
	run := store.GetRunVersionParams{OrgID: a.Org.ID, ID: req.RunId}
	if _, err := s.Store.GetRunVersion(ctx, run); errors.Is(err, store.ErrNotFound) {
		return nil, problem(http.StatusNotFound, "no such run")
	} else if err != nil {
		return nil, err
	}
	return eventStream(func(w http.ResponseWriter) {
		s.streams.Add(1)
		defer s.streams.Add(-1)
		if err := s.streamRun(ctx, w, run, deref(req.Params.LastEventID)); err != nil && ctx.Err() == nil {
			s.Log.WarnContext(ctx, "run event stream ended", slog.Any("error", err))
		}
	}), nil
}

// streamRun writes run's events to w until the run finishes, the client
// leaves, the server drains or streamMax passes. last is the version the
// client already has.
func (s *Server) streamRun(ctx context.Context, w http.ResponseWriter, run store.GetRunVersionParams, last string) error {
	out, err := openStream(w)
	if err != nil {
		return err
	}
	poll, ping, end := time.NewTicker(streamPoll), time.NewTicker(streamPing), time.NewTimer(streamMax)
	defer poll.Stop()
	defer ping.Stop()
	defer end.Stop()
	for {
		now, err := s.Store.GetRunVersion(ctx, run)
		if errors.Is(err, store.ErrNotFound) {
			return nil // the run was deleted
		}
		if err != nil {
			return err
		}
		finished := orchestrator.Finished(now.Status)
		if now.Version != last {
			if err := out.event(now.Version, RunEvent{Status: RunStatus(now.Status), Finished: finished}); err != nil {
				return err
			}
			last = now.Version
		}
		if finished {
			return nil
		}
		select {
		case <-poll.C:
		case <-ping.C:
			if err := out.send(": ping\n\n"); err != nil {
				return err
			}
		case <-ctx.Done():
			return nil
		case <-httpx.Draining(ctx):
			return nil
		case <-end.C:
			return nil
		}
	}
}

// sse writes Server-Sent Events.
type sse struct {
	w  http.ResponseWriter
	rc *http.ResponseController
}

// openStream sends the headers of an event stream and a first comment, so
// the client knows at once that it is connected.
func openStream(w http.ResponseWriter) (sse, error) {
	out := sse{w: w, rc: http.NewResponseController(w)}
	// The server's read timeout would otherwise cancel the request mid-stream.
	if err := out.rc.SetReadDeadline(time.Time{}); err != nil {
		return sse{}, fmt.Errorf("lift the read deadline: %w", err)
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-store, no-transform") // no-transform: a compressing proxy would hold events back
	w.WriteHeader(http.StatusOK)
	return out, out.send(": connected\n\n")
}

// event sends a run event marked with id.
func (o sse) event(id string, ev RunEvent) error {
	data, err := json.Marshal(ev)
	if err != nil {
		return fmt.Errorf("encode event: %w", err)
	}
	return o.send(fmt.Sprintf("event: run\nid: %s\ndata: %s\n\n", id, data))
}

// send writes msg and flushes it, within streamWrite.
func (o sse) send(msg string) error {
	if err := o.rc.SetWriteDeadline(time.Now().Add(streamWrite)); err != nil {
		return fmt.Errorf("set the write deadline: %w", err)
	}
	if _, err := o.w.Write([]byte(msg)); err != nil {
		return fmt.Errorf("write event: %w", err)
	}
	if err := o.rc.Flush(); err != nil {
		return fmt.Errorf("flush event: %w", err)
	}
	return nil
}
