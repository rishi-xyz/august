// Package llm is what every LLM gateway shares (checklist 4.1,
// .docs/03-architecture/test-agent.md#llm-gateway): the provider and models
// it was configured with and their prices, the policy a request must pass,
// and forwarding to the provider. The control plane's gateway adds the per-run budget kept in
// Postgres; a self-hosted runner's gateway keeps it in memory.
//
// Requests and replies are the Messages API's own, forwarded as bytes, so
// the agent uses Anthropic's SDK unchanged and prompt caching sees exactly
// what the agent sent.
package llm

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"time"

	"github.com/anthropics/anthropic-sdk-go/v2"
	"github.com/anthropics/anthropic-sdk-go/v2/option"
	"github.com/shopspring/decimal"
)

// Limits on one request.
const (
	// MaxTokens caps max_tokens: the agent's steps are short, and a
	// non-streamed reply this long still returns well within timeout.
	MaxTokens = 32_000
	// MaxBody caps a request body; screenshots make requests large.
	MaxBody = 20 << 20
	// timeout bounds one call to the provider, retries included.
	timeout = 5 * time.Minute
)

// ErrInvalid is a request a gateway does not forward.
var ErrInvalid = errors.New("request refused")

// ErrNoCost is a reply whose cost is unknown: the model has no price and
// the provider did not report one.
var ErrNoCost = errors.New("the cost of the call is unknown")

// Upstream is the provider's own answer to a request it refused or failed;
// a gateway passes it on.
type Upstream struct {
	Status int
	Body   []byte
}

// Error describes the provider's answer.
func (e *Upstream) Error() string { return fmt.Sprintf("provider answered %d", e.Status) }

// Request is a checked Messages request.
type Request struct {
	// Model is the requested model's ID, one of Provider.Models.
	Model string
	body  []byte
}

// Check parses body and refuses what a gateway does not forward: models
// other than p's, streaming, oversized replies, and anything that runs on the
// provider's side (server tools such as web search or code execution, MCP
// servers, containers), which would give a sandboxed agent a way out past
// its egress allowlist.
func (p *Provider) Check(body []byte) (Request, error) {
	var r struct {
		Model      string            `json:"model"`
		MaxTokens  int64             `json:"max_tokens"`
		Stream     bool              `json:"stream"`
		Tools      []json.RawMessage `json:"tools"`
		MCPServers json.RawMessage   `json:"mcp_servers"`
		Container  json.RawMessage   `json:"container"`
	}
	if err := json.Unmarshal(body, &r); err != nil {
		return Request{}, fmt.Errorf("%w: the body is not a Messages request: %w", ErrInvalid, err)
	}
	switch {
	case r.Model == "" || !slices.Contains(slices.Collect(maps.Values(p.Models)), r.Model):
		return Request{}, fmt.Errorf("%w: model %q is not offered", ErrInvalid, r.Model)
	case r.Stream:
		return Request{}, fmt.Errorf("%w: streaming is not supported", ErrInvalid)
	case r.MaxTokens < 1 || r.MaxTokens > MaxTokens:
		return Request{}, fmt.Errorf("%w: max_tokens must be 1 to %d", ErrInvalid, MaxTokens)
	case present(r.MCPServers), present(r.Container):
		return Request{}, fmt.Errorf("%w: MCP servers and containers are not allowed", ErrInvalid)
	}
	for i, t := range r.Tools {
		var tool struct {
			Type string `json:"type"`
		}
		if err := json.Unmarshal(t, &tool); err != nil || (tool.Type != "" && tool.Type != "custom") {
			return Request{}, fmt.Errorf("%w: tool %d: only the agent's own tools are allowed, not %q", ErrInvalid, i, tool.Type)
		}
	}
	if p.quick {
		var err error
		if body, err = withoutThinking(body); err != nil {
			return Request{}, err
		}
	}
	return Request{Model: r.Model, body: body}, nil
}

// withoutThinking is a Messages request with thinking off, unless it says.
func withoutThinking(body []byte) ([]byte, error) {
	var req map[string]json.RawMessage
	if err := json.Unmarshal(body, &req); err != nil {
		return nil, fmt.Errorf("%w: the body is not a Messages request: %w", ErrInvalid, err)
	}
	if present(req["thinking"]) {
		return body, nil
	}
	req["thinking"] = json.RawMessage(`{"type":"disabled"}`)
	return json.Marshal(req)
}

// present reports whether a JSON field was set to something other than null.
func present(v json.RawMessage) bool { return len(v) > 0 && string(v) != "null" }

// Call is one forwarded request's outcome.
type Call struct {
	// Reply is the provider's response body.
	Reply   []byte
	Usage   Usage
	Cost    decimal.Decimal
	Latency time.Duration
}

// Client forwards checked requests to a provider.
type Client struct {
	c anthropic.Client
	p *Provider
}

// NewClient returns a Client for p; opts are extra SDK options.
//
// SECURITY: nothing is read from ANTHROPIC_* variables, whose credentials
// or headers must not reach another provider.
func NewClient(p *Provider, opts ...option.RequestOption) *Client {
	base := []option.RequestOption{
		option.WithoutEnvironmentDefaults(), option.WithAPIKey(p.key), option.WithBaseURL(p.BaseURL.String()),
		option.WithRequestTimeout(timeout),
	}
	return &Client{c: anthropic.NewClient(append(base, opts...)...), p: p}
}

// Provider returns the provider c calls.
func (c *Client) Provider() *Provider { return c.p }

// Forward sends r and prices the reply. A refusal or failure the provider
// reports is an *Upstream.
func (c *Client) Forward(ctx context.Context, r Request) (Call, error) {
	start := time.Now()
	var reply []byte
	if err := c.c.Post(ctx, "v1/messages", json.RawMessage(r.body), &reply); err != nil {
		if apiErr, ok := errors.AsType[*anthropic.Error](err); ok {
			return Call{}, &Upstream{Status: apiErr.StatusCode, Body: []byte(apiErr.RawJSON())}
		}
		return Call{}, fmt.Errorf("call the provider: %w", err)
	}
	var resp struct {
		Usage Usage `json:"usage"`
	}
	if err := json.Unmarshal(reply, &resp); err != nil {
		return Call{}, fmt.Errorf("read the provider's reply: %w", err)
	}
	cost, err := c.p.cost(r.Model, resp.Usage)
	if err != nil {
		return Call{}, err
	}
	return Call{Reply: reply, Usage: resp.Usage, Cost: cost, Latency: time.Since(start)}, nil
}

// cost is what u cost on model: by its price, else as the provider reported.
func (p *Provider) cost(model string, u Usage) (decimal.Decimal, error) {
	if m, ok := p.prices[model]; ok {
		return m.Cost(u), nil
	}
	if usd, ok := u.reported(); ok {
		return usd, nil
	}
	return decimal.Zero, fmt.Errorf("%w: set the price of %s", ErrNoCost, model)
}
