package llm

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/shopspring/decimal"
)

// Environment that chooses the model provider. The control plane, `august
// run` and the run's gateway container all read the same names.
const (
	// EnvProvider is one of ProviderNames; unset means anthropic.
	EnvProvider = "AUGUST_LLM_PROVIDER"
	// EnvKey is the provider's API key.
	EnvKey = "AUGUST_LLM_API_KEY" //nolint:gosec // a variable's name, not a credential
	// EnvBaseURL replaces the provider's address.
	EnvBaseURL = "AUGUST_LLM_BASE_URL"
	// EnvModel is the model for every purpose.
	EnvModel = "AUGUST_LLM_MODEL"
	// EnvModels overrides it by purpose: "explore=a,triage=b".
	EnvModels = "AUGUST_LLM_MODELS"
	// EnvPrices are USD per million tokens: "model=input/output" or
	// "model=input/cached/output", separated by commas.
	EnvPrices = "AUGUST_LLM_PRICES"
)

// FromEnv reads the provider from the environment; nil means none is
// configured, so there are no model calls.
func FromEnv(getenv func(string) string) (*Provider, error) {
	get := func(name string) string { return strings.TrimSpace(getenv(name)) }
	s := Settings{Provider: get(EnvProvider), BaseURL: get(EnvBaseURL), Key: get(EnvKey), Model: get(EnvModel)}
	models, prices := get(EnvModels), get(EnvPrices)
	if s.Provider == "" && s.BaseURL == "" && s.Key == "" && s.Model == "" && models == "" && prices == "" {
		return nil, nil //nolint:nilnil // no provider is a valid state
	}
	var err error
	if s.Models, err = parsePairs(EnvModels, models, func(v string) (string, error) { return v, nil }); err != nil {
		return nil, err
	}
	if s.Prices, err = parsePairs(EnvPrices, prices, parsePrice); err != nil {
		return nil, err
	}
	p, err := NewProvider(s)
	if err != nil {
		return nil, fmt.Errorf("%s…: %w", "AUGUST_LLM_", err)
	}
	return p, nil
}

// Env is s as FromEnv reads it.
func (s Settings) Env() map[string]string {
	env := map[string]string{
		EnvProvider: s.Provider, EnvBaseURL: s.BaseURL, EnvKey: s.Key, EnvModel: s.Model,
		EnvModels: formatPairs(s.Models, func(m string) string { return m }),
		EnvPrices: formatPairs(s.Prices, TokenPrice.String),
	}
	maps.DeleteFunc(env, func(_, v string) bool { return v == "" })
	return env
}

// String is t as EnvPrices has it.
func (t TokenPrice) String() string {
	if t.CacheRead != nil {
		return t.Input.String() + "/" + t.CacheRead.String() + "/" + t.Output.String()
	}
	return t.Input.String() + "/" + t.Output.String()
}

// parsePrice reads "input/output" or "input/cached/output".
func parsePrice(v string) (TokenPrice, error) {
	parts := strings.Split(v, "/")
	if len(parts) != 2 && len(parts) != 3 {
		return TokenPrice{}, fmt.Errorf("%q is not input/output or input/cached/output", v)
	}
	usd := make([]decimal.Decimal, len(parts))
	for i, part := range parts {
		var err error
		if usd[i], err = decimal.NewFromString(strings.TrimSpace(part)); err != nil {
			return TokenPrice{}, fmt.Errorf("%q is not an amount in USD", part)
		}
	}
	t := TokenPrice{Input: usd[0], Output: usd[len(usd)-1]}
	if len(usd) == 3 {
		t.CacheRead = &usd[1]
	}
	return t, nil
}

// parsePairs reads "key=value,key=value". Model names may hold / and :.
func parsePairs[V any](name, s string, parse func(string) (V, error)) (map[string]V, error) {
	if s == "" {
		return nil, nil //nolint:nilnil // nothing set
	}
	out := map[string]V{}
	for pair := range strings.SplitSeq(s, ",") {
		k, v, ok := strings.Cut(pair, "=")
		k, v = strings.TrimSpace(k), strings.TrimSpace(v)
		if !ok || k == "" || v == "" {
			return nil, fmt.Errorf("%w: %s: %q is not name=value", ErrSettings, name, pair)
		}
		parsed, err := parse(v)
		if err != nil {
			return nil, fmt.Errorf("%w: %s: %w", ErrSettings, name, err)
		}
		out[k] = parsed
	}
	return out, nil
}

// formatPairs is parsePairs's inverse, sorted by key.
func formatPairs[V any](m map[string]V, format func(V) string) string {
	pairs := make([]string, 0, len(m))
	for _, k := range slices.Sorted(maps.Keys(m)) {
		pairs = append(pairs, k+"="+format(m[k]))
	}
	return strings.Join(pairs, ",")
}
