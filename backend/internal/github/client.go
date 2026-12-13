// Package github talks to GitHub: the REST API, OAuth with PKCE, GitHub App
// authentication and webhook verification. It holds no product logic; the
// auth and githubapp packages decide what to do with the answers.
package github

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// APIVersion is the REST API version every request asks for.
const APIVersion = "2022-11-28"

// maxBody caps how much of one API response is read.
const maxBody = 4 << 20

// ErrNotFound is returned for a 404, which GitHub also uses for "no access".
var ErrNotFound = errors.New("github: not found")

// APIError is a non-2xx answer from the API.
type APIError struct {
	Method, Path string
	Status       int
}

func (e *APIError) Error() string {
	return fmt.Sprintf("github: %s %s: status %d", e.Method, e.Path, e.Status)
}

// Is makes a 404 APIError match ErrNotFound.
func (e *APIError) Is(target error) bool {
	return target == ErrNotFound && e.Status == http.StatusNotFound
}

// Client calls the REST API.
type Client struct {
	base string
	http *http.Client
}

// NewClient returns a Client for apiURL (https://api.github.com, or a GitHub
// Enterprise or test server). A nil hc uses one with a 10-second timeout.
func NewClient(apiURL *url.URL, hc *http.Client) *Client {
	if hc == nil {
		hc = &http.Client{Timeout: 10 * time.Second}
	}
	return &Client{base: strings.TrimRight(apiURL.String(), "/"), http: hc}
}

// do sends method path with a bearer token, encodes in (if non-nil) as JSON
// and decodes the response into out (if non-nil).
func (c *Client) do(ctx context.Context, method, token, path string, in, out any) error {
	var body io.Reader
	if in != nil {
		b, err := json.Marshal(in)
		if err != nil {
			return fmt.Errorf("github: encode %s: %w", path, err)
		}
		body = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.base+path, body)
	if err != nil {
		return fmt.Errorf("github: build %s: %w", path, err)
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", APIVersion)
	if in != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("github: %s %s: %w", method, path, err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return &APIError{Method: method, Path: path, Status: resp.StatusCode}
	}
	if out == nil {
		return nil
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxBody)).Decode(out); err != nil {
		return fmt.Errorf("github: decode %s: %w", path, err)
	}
	return nil
}

// pageSize is the largest page the list endpoints allow.
const pageSize = 100

// maxPages bounds a listing (100 pages × 100 items).
const maxPages = 100

// list fetches every page of a list endpoint whose items sit under a key of
// the response object, e.g. {"total_count": 3, "repositories": [...]}.
func list[T any](ctx context.Context, c *Client, token, path, key string) ([]T, error) {
	var all []T
	sep := "?"
	if strings.Contains(path, "?") {
		sep = "&"
	}
	for page := 1; page <= maxPages; page++ {
		var resp map[string]json.RawMessage
		if err := c.do(ctx, http.MethodGet, token, fmt.Sprintf("%s%sper_page=%d&page=%d", path, sep, pageSize, page), nil, &resp); err != nil {
			return nil, err
		}
		var items []T
		if raw, ok := resp[key]; ok {
			if err := json.Unmarshal(raw, &items); err != nil {
				return nil, fmt.Errorf("github: decode %s: %w", path, err)
			}
		}
		all = append(all, items...)
		if len(items) < pageSize {
			return all, nil
		}
	}
	return nil, fmt.Errorf("github: %s has more than %d pages", path, maxPages)
}
