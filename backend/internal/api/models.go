package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"

	"github.com/shopspring/decimal"

	"github.com/august-dev/august/backend/internal/models"
	"github.com/august-dev/august/backend/internal/ratelimit"
	"github.com/august-dev/august/backend/internal/store"

	"github.com/august-dev/august/runner/llm"
)

// GetModels returns whose AI models the org's runs use.
func (s *Server) GetModels(ctx context.Context, _ GetModelsRequestObject) (GetModelsResponseObject, error) {
	a, err := access(ctx)
	if err != nil {
		return nil, err
	}
	p, row, err := s.Models.Get(ctx, a.Org.ID)
	if errors.Is(err, models.ErrNone) {
		// SECURITY: the default's address and key are August's own business.
		out := ModelSettings{Models: llm.PurposeModels, Overrides: map[string]string{}, Prices: map[string]ModelPrice{}}
		if d := s.LLM.Default(); d != nil {
			name := ModelProvider(d.Name)
			out.Provider, out.Models = &name, d.Models
		}
		return GetModels200JSONResponse(out), nil
	}
	if err != nil {
		return nil, err
	}
	return GetModels200JSONResponse(toModelSettings(p, row)), nil
}

// PutModels chooses the org's provider and models.
func (s *Server) PutModels(ctx context.Context, req PutModelsRequestObject) (PutModelsResponseObject, error) {
	a, user, err := accessAndIdentity(ctx)
	if err != nil {
		return nil, err
	}
	b := req.Body
	set := llm.Settings{Provider: string(b.Provider), BaseURL: deref(b.BaseUrl), Key: deref(b.ApiKey), Model: deref(b.Model)}
	if b.Overrides != nil {
		set.Models = map[string]string{}
		for purpose, m := range *b.Overrides {
			if m != "" {
				set.Models[purpose] = m
			}
		}
	}
	if set.Prices, err = toPrices(b.Prices); err != nil {
		return nil, err
	}
	p, row, err := s.Models.Put(ctx, a.Org.ID, user, set)
	if errors.Is(err, llm.ErrSettings) || errors.Is(err, models.ErrKeyAgain) {
		return nil, problem(http.StatusUnprocessableEntity, err.Error())
	}
	if err != nil {
		return nil, err
	}
	return PutModels200JSONResponse(toModelSettings(p, row)), nil
}

// DeleteModels returns the org to August's default models.
func (s *Server) DeleteModels(ctx context.Context, _ DeleteModelsRequestObject) (DeleteModelsResponseObject, error) {
	a, err := access(ctx)
	if err != nil {
		return nil, err
	}
	if err := s.Models.Delete(ctx, a.Org.ID); err != nil {
		return nil, err
	}
	return DeleteModels204Response{}, nil
}

// CheckModels asks each of the org's models for one small tool call.
func (s *Server) CheckModels(ctx context.Context, _ CheckModelsRequestObject) (CheckModelsResponseObject, error) {
	a, err := access(ctx)
	if err != nil {
		return nil, err
	}
	probes, err := s.Models.Check(ctx, a.Org.ID)
	switch {
	case errors.Is(err, models.ErrNone):
		return nil, problem(http.StatusConflict, err.Error())
	case errors.Is(err, ratelimit.ErrLimited):
		return nil, tooManyRequests(err, "too many checks for your org; try again later")
	case err != nil:
		return nil, err
	}
	out := make(CheckModels200JSONResponse, len(probes))
	for i, p := range probes {
		out[i] = ModelCheck{Model: p.Model, Ok: p.Err == nil, CostUsd: p.Call.Cost.StringFixed(6), LatencyMs: p.Call.Latency.Milliseconds()}
		if p.Err != nil {
			why := probeText(p.Err)
			out[i].Error = &why
		}
		s.Log.InfoContext(ctx, "model check", slog.String("org_id", a.Org.ID.String()), slog.String("model", p.Model),
			slog.String("cost_usd", out[i].CostUsd), slog.Any("error", p.Err))
	}
	return out, nil
}

// maxProbeText bounds how much of a provider's own message is shown.
const maxProbeText = 300

// probeText is why a model cannot be used, for the person who chose it.
func probeText(err error) string {
	if up, ok := errors.AsType[*llm.Upstream](err); ok {
		var body struct {
			Error struct {
				Message string `json:"message"`
			} `json:"error"`
		}
		_ = json.Unmarshal(up.Body, &body) // no message then
		if msg := []rune(body.Error.Message); len(msg) > 0 {
			return fmt.Sprintf("The provider answered %d: %s", up.Status, string(msg[:min(len(msg), maxProbeText)]))
		}
		return fmt.Sprintf("The provider answered %d.", up.Status)
	}
	switch {
	case errors.Is(err, llm.ErrNoTools):
		return "It answered but didn't call the tool it was asked to. August needs a model that supports tool calls."
	case errors.Is(err, llm.ErrNoCost):
		return "The provider didn't say what the call cost. Give the model's price."
	case errors.Is(err, context.DeadlineExceeded):
		return "It took too long to answer."
	}
	return "The provider could not be reached."
}

// toModelSettings maps an org's own choice to the API shape.
func toModelSettings(p *llm.Provider, row store.OrgModel) ModelSettings {
	set, name := p.Settings(), ModelProvider(p.Name)
	out := ModelSettings{
		Own: true, Provider: &name, BaseUrl: optional(set.BaseURL), HasKey: row.KeyCiphertext != nil, Model: optional(set.Model),
		Models: p.Models, Overrides: map[string]string{}, Prices: map[string]ModelPrice{}, UpdatedAt: &row.UpdatedAt,
	}
	for purpose, m := range set.Models {
		out.Overrides[purpose] = m
	}
	for m, t := range set.Prices {
		price := ModelPrice{Input: t.Input.String(), Output: t.Output.String()}
		if t.CacheRead != nil {
			price.CacheRead = optional(t.CacheRead.String())
		}
		out.Prices[m] = price
	}
	return out
}

// toPrices reads prices, which the API has as decimal strings.
func toPrices(in *map[string]ModelPrice) (map[string]llm.TokenPrice, error) {
	if in == nil {
		return nil, nil //nolint:nilnil // none given
	}
	out := make(map[string]llm.TokenPrice, len(*in))
	for m, price := range *in {
		t := llm.TokenPrice{}
		var err error
		if t.Input, err = decimal.NewFromString(price.Input); err == nil {
			t.Output, err = decimal.NewFromString(price.Output)
		}
		if err == nil && price.CacheRead != nil {
			var read decimal.Decimal
			read, err = decimal.NewFromString(*price.CacheRead)
			t.CacheRead = &read
		}
		if err != nil {
			return nil, problem(http.StatusUnprocessableEntity, "a price is an amount in USD, such as 0.30")
		}
		out[m] = t
	}
	return out, nil
}
