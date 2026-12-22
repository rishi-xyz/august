package llm

import (
	"github.com/shopspring/decimal"

	"github.com/august-dev/august/runner/client"
)

// Price is USD per million tokens of each kind.
type Price struct {
	Input, CacheWrite5m, CacheWrite1h, CacheRead, Output decimal.Decimal
}

// Model is a model the gateway allows, with its prices.
type Model struct {
	Price
	// Long, when set, prices a request whose prompt (input, cache writes and
	// cache reads together) is over LongAbove tokens.
	Long      *Price
	LongAbove int64
}

// usd parses a price; the table below is constant, so a bad entry is a bug.
func usd(s string) decimal.Decimal { return decimal.RequireFromString(s) }

// The model tiers (.docs/03-architecture/test-agent.md#llm-gateway).
const (
	small = "claude-haiku-5-5"
	mid   = "claude-sonnet-5-5"
	top   = "claude-opus-5-5"
)

// PurposeModels is the model the agent calls for each purpose (LLMPurpose
// in api/openapi.yaml): small for judging, mid for exploring, healing and
// proposing an august.yml, top only for hard triage. Runners get it in their config.
var PurposeModels = map[string]string{"explore": mid, "heal": mid, "judge": small, "triage": top, "setup": mid}

// Models are the models the gateway forwards to, and what they cost.
// Checked against https://platform.claude.com/docs/en/about-claude/pricing
// on 2026-12-16; recheck when adding a model or when Anthropic's prices
// change. A model missing here is refused, so cost is never unknown.
var Models = map[string]Model{
	top: {Price: Price{
		Input: usd("4"), CacheWrite5m: usd("5"), CacheWrite1h: usd("8"), CacheRead: usd("0.20"), Output: usd("20"),
	}},
	mid: {Price: Price{
		Input: usd("2"), CacheWrite5m: usd("2.50"), CacheWrite1h: usd("4"), CacheRead: usd("0.10"), Output: usd("10"),
	}},
	small: {
		Price: Price{
			Input: usd("0.10"), CacheWrite5m: usd("0.125"), CacheWrite1h: usd("0.20"), CacheRead: usd("0.01"), Output: usd("0.50"),
		},
		Long: &Price{
			Input: usd("0.50"), CacheWrite5m: usd("0.625"), CacheWrite1h: usd("1"), CacheRead: usd("0.05"), Output: usd("2.50"),
		},
		LongAbove: 100_000,
	},
}

// Usage is the token usage of one response, as the Messages API reports it.
type Usage struct {
	InputTokens              int64 `json:"input_tokens"`
	OutputTokens             int64 `json:"output_tokens"`
	CacheCreationInputTokens int64 `json:"cache_creation_input_tokens"`
	CacheReadInputTokens     int64 `json:"cache_read_input_tokens"`
	CacheCreation            *struct {
		Ephemeral5m int64 `json:"ephemeral_5m_input_tokens"`
		Ephemeral1h int64 `json:"ephemeral_1h_input_tokens"`
	} `json:"cache_creation"`
}

// prompt is every input token of the request, cached or not.
func (u Usage) prompt() int64 {
	return u.InputTokens + u.CacheCreationInputTokens + u.CacheReadInputTokens
}

// Cost is what u costs on m. Cache writes without a breakdown are priced as
// 5-minute writes, the default TTL.
func (m Model) Cost(u Usage) decimal.Decimal {
	p := m.Price
	if m.Long != nil && u.prompt() > m.LongAbove {
		p = *m.Long
	}
	write5m, write1h := u.CacheCreationInputTokens, int64(0)
	if u.CacheCreation != nil {
		write5m, write1h = u.CacheCreation.Ephemeral5m, u.CacheCreation.Ephemeral1h
	}
	million := decimal.NewFromInt(1_000_000)
	sum := decimal.Zero
	for _, part := range []struct {
		tokens int64
		price  decimal.Decimal
	}{
		{u.InputTokens, p.Input},
		{write5m, p.CacheWrite5m},
		{write1h, p.CacheWrite1h},
		{u.CacheReadInputTokens, p.CacheRead},
		{u.OutputTokens, p.Output},
	} {
		sum = sum.Add(decimal.NewFromInt(part.tokens).Mul(part.price))
	}
	return sum.Div(million).Round(6)
}

// ClientModels is PurposeModels as the runner protocol names them: the
// models a self-hosted run's agent asks its own gateway for.
func ClientModels() client.LLMModels {
	m := PurposeModels
	return client.LLMModels{Explore: m["explore"], Heal: m["heal"], Judge: m["judge"], Triage: m["triage"]}
}
