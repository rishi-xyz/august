package upload

import (
	"fmt"
	"io"
	"net/http"
	"strconv"
	"time"
)

// maxAttempts bounds how often one request is sent.
const maxAttempts = 4

// maxRetryAfter caps how long a Retry-After may make a retry wait.
const maxRetryAfter = time.Minute

// retrying sends a request again after a failure that may pass: a busy or
// restarting server (429, 502, 503, 504), and, for a request that is safe to
// repeat, a lost connection or a 500. A runner POST is safe to repeat when it
// carries an Idempotency-Key: the API answers a repeat with the first
// response. Registration has no key, so it is never repeated after the
// server may have acted on it.
type retrying struct {
	next     *http.Client
	attempts int
	wait     time.Duration
}

// Do sends req, retrying with exponential backoff (or the server's Retry-After).
func (d *retrying) Do(req *http.Request) (*http.Response, error) {
	wait := d.wait
	for attempt := 1; ; attempt++ {
		resp, err := d.next.Do(req) //nolint:gosec // the URL is the API's, or a presigned upload URL it gave
		if attempt == d.attempts || !retryable(req, resp, err) {
			return resp, err
		}
		pause := wait
		if resp != nil {
			if ra := retryAfter(resp); ra > 0 {
				pause = ra
			}
			_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<16)) // reuse the connection
			_ = resp.Body.Close()
		}
		if err := rewind(req); err != nil {
			return nil, err
		}
		select {
		case <-req.Context().Done():
			return nil, fmt.Errorf("retry %s %s: %w", req.Method, req.URL.Path, req.Context().Err())
		case <-time.After(pause):
		}
		wait *= 2
	}
}

// retryable reports whether a failed attempt may be sent again.
func retryable(req *http.Request, resp *http.Response, err error) bool {
	repeatable := req.Method == http.MethodGet || req.Method == http.MethodPut || req.Header.Get("Idempotency-Key") != ""
	if err != nil {
		return repeatable && req.Context().Err() == nil
	}
	switch resp.StatusCode {
	case http.StatusTooManyRequests, http.StatusBadGateway, http.StatusServiceUnavailable, http.StatusGatewayTimeout:
		return true
	case http.StatusInternalServerError:
		return repeatable
	}
	return false
}

// retryAfter is the response's Retry-After in seconds, capped; 0 when absent.
func retryAfter(resp *http.Response) time.Duration {
	s, err := strconv.Atoi(resp.Header.Get("Retry-After"))
	if err != nil || s <= 0 {
		return 0
	}
	return min(time.Duration(s)*time.Second, maxRetryAfter)
}

// rewind gives req a fresh body for the next attempt.
func rewind(req *http.Request) error {
	if req.Body == nil || req.GetBody == nil {
		return nil
	}
	b, err := req.GetBody()
	if err != nil {
		return fmt.Errorf("retry %s %s: %w", req.Method, req.URL.Path, err)
	}
	req.Body = b
	return nil
}
