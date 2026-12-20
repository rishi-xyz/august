package llm

import (
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"sync"

	"github.com/shopspring/decimal"
)

// DefaultRunBudgetUSD is what one run may spend on model calls unless
// configured otherwise: the control plane's AUGUST_LLM_RUN_BUDGET_USD
// default, and a self-hosted run's.
const DefaultRunBudgetUSD = "5"

// GatewayPath is the gateway's route: the control plane's, under the
// runner protocol (api/openapi.yaml, llmMessages). The agent points
// Anthropic's SDK at the part before /v1/messages, so it has one code path
// for both gateways.
const GatewayPath = "/v1/runner/runs/{run_id}/llm/v1/messages"

// Environment of `august gateway`, set by the run pipeline (runner/flows)
// on the gateway's container only: never the app's or the agent's.
const (
	// GatewayKeyEnv holds the customer's Anthropic key.
	GatewayKeyEnv = "ANTHROPIC_API_KEY"
	// GatewayTokenEnv holds the bearer the agent must send.
	GatewayTokenEnv = "AUGUST_GATEWAY_TOKEN" //nolint:gosec // a variable's name, not a credential
)

// ErrBudget means the run has spent its budget.
var ErrBudget = errors.New("the run's LLM budget is spent")

// Gateway is a self-hosted run's LLM gateway (august gateway): the agent's
// model calls reach the customer's own key through it, checked by Check
// and within a budget kept in memory for the run. The control plane's
// gateway does the same with August's key and a budget kept in Postgres.
type Gateway struct {
	client *Client
	// token is the bearer the agent must send: the gateway runs on the
	// sandbox network, which the app is on too.
	token  string
	budget decimal.Decimal
	log    *slog.Logger

	mu    sync.Mutex
	spent decimal.Decimal
}

// NewGateway returns a Gateway that forwards with c, to callers sending
// token, until budget USD is spent.
func NewGateway(c *Client, token string, budget decimal.Decimal, log *slog.Logger) *Gateway {
	return &Gateway{client: c, token: token, budget: budget, log: log}
}

// Handler serves GatewayPath.
func (g *Gateway) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST "+GatewayPath, g.serve)
	return mux
}

// Spent is what the run's calls cost so far.
func (g *Gateway) Spent() decimal.Decimal {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.spent
}

func (g *Gateway) serve(w http.ResponseWriter, r *http.Request) {
	if subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), []byte("Bearer "+g.token)) != 1 {
		problem(w, http.StatusUnauthorized, "the gateway's token is required")
		return
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, MaxBody))
	if err != nil {
		problem(w, http.StatusRequestEntityTooLarge, "request body too large")
		return
	}
	reply, err := g.call(r, body)
	if up, ok := errors.AsType[*Upstream](err); ok {
		if up.Status == http.StatusUnauthorized || up.Status == http.StatusForbidden {
			// The customer's key, not the agent's token: the agent cannot fix it.
			g.log.ErrorContext(r.Context(), "the LLM provider refused the key", "status", up.Status)
			problem(w, http.StatusBadGateway, "the LLM provider refused the key: check ANTHROPIC_API_KEY")
			return
		}
		respond(w, up.Status, up.Body)
		return
	}
	switch {
	case errors.Is(err, ErrInvalid):
		problem(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, ErrBudget):
		problem(w, http.StatusForbidden, err.Error())
	case err != nil:
		g.log.ErrorContext(r.Context(), "LLM gateway", "error", err.Error())
		problem(w, http.StatusBadGateway, "the LLM provider could not be reached")
	default:
		respond(w, http.StatusOK, reply)
	}
}

// call checks the request and the budget, forwards it, and adds its cost.
// Concurrent calls can each overshoot the budget by their own cost, as on
// the control plane.
func (g *Gateway) call(r *http.Request, body []byte) ([]byte, error) {
	req, err := Check(body)
	if err != nil {
		return nil, err
	}
	if spent := g.Spent(); spent.GreaterThanOrEqual(g.budget) {
		return nil, fmt.Errorf("%w: %s of %s USD", ErrBudget, spent.StringFixed(2), g.budget.StringFixed(2))
	}
	call, err := g.client.Forward(r.Context(), req)
	if err != nil {
		return nil, err
	}
	g.mu.Lock()
	g.spent = g.spent.Add(call.Cost)
	g.mu.Unlock()
	return call.Reply, nil
}

// problem writes an RFC 9457 problem, which Anthropic's SDK shows as the
// error's message.
func problem(w http.ResponseWriter, status int, detail string) {
	b, _ := json.Marshal(map[string]any{"type": "about:blank", "title": http.StatusText(status), "status": status, "detail": detail})
	w.Header().Set("Content-Type", "application/problem+json")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(status)
	_, _ = w.Write(b)
}

// respond writes the provider's JSON as is.
func respond(w http.ResponseWriter, status int, body []byte) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(status)
	// gosec G705 (XSS) does not apply: the provider's JSON, served as JSON
	// to the run's agent.
	_, _ = w.Write(body) //nolint:gosec // see above
}

// AnthropicHost is the provider's API host: the one host a self-hosted
// run's gateway must reach (sandbox.Spec.AgentEgress).
const AnthropicHost = "api.anthropic.com"
