// Package health waits for an app to answer its health check: an HTTP 2xx
// on a URL (sandbox.md, boot step 6).
package health

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"
)

// Check polls url every interval until it answers 2xx, and returns nil
// then. When ctx ends first, it returns an error with the last answer seen,
// which tells the user what went wrong (refused, 404, a redirect to sign
// in). It goes direct, never through a proxy, and does not follow
// redirects: a health path must answer by itself.
func Check(ctx context.Context, url string, interval time.Duration) error {
	c := &http.Client{
		Transport: &http.Transport{Proxy: nil, DisableKeepAlives: true},
		Timeout:   5 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	last := errors.New("no answer yet")
	for {
		last = probe(ctx, c, url, last)
		if last == nil {
			return nil
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("%s did not answer 2xx: %w", url, last)
		case <-time.After(interval):
		}
	}
}

// probe makes one request; prev is kept when ctx ended the request, so the
// error names what the app did, not the deadline.
func probe(ctx context.Context, c *http.Client, url string, prev error) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	res, err := c.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return prev
		}
		return err
	}
	defer func() { _ = res.Body.Close() }()
	_, _ = io.Copy(io.Discard, io.LimitReader(res.Body, 64<<10))
	if res.StatusCode >= 200 && res.StatusCode < 300 {
		return nil
	}
	if loc := res.Header.Get("Location"); loc != "" {
		return fmt.Errorf("status %d, redirecting to %s", res.StatusCode, loc)
	}
	return fmt.Errorf("status %d", res.StatusCode)
}
