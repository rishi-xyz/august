package llm

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"sync"
)

// ErrNoTools is a model that answers but does not call tools as asked: the
// agent works through tools only, so it cannot use this model.
var ErrNoTools = errors.New("the model did not call the tool it was asked to")

// probeTokens bounds a probe's reply; thinking models need the room.
const probeTokens = 2_000

// probeRequest asks for the one tool call a working agent model makes.
const probeRequest = `{"model":%s,"max_tokens":%d,` +
	`"system":"You test web apps by calling tools. Always answer with a tool call.",` +
	`"tools":[{"name":"click","description":"Click an element.","input_schema":{"type":"object",` +
	`"properties":{"role":{"type":"string"},"name":{"type":"string"}},"required":["role","name"]}}],` +
	`"messages":[{"role":"user","content":"The page has one element: button \"Sign in\". Click it."}]}`

// Probe is one model's check.
type Probe struct {
	Model string
	Call  Call
	// Err is why the agent cannot use the model: ErrNoTools, an *Upstream,
	// or a provider that could not be reached.
	Err error
}

// ProbeModels asks each of the provider's models, at the same time, for one
// small tool call.
func (c *Client) ProbeModels(ctx context.Context) []Probe {
	models := slices.Compact(slices.Sorted(maps.Values(c.p.Models)))
	probes := make([]Probe, len(models))
	var wg sync.WaitGroup
	for i, m := range models {
		wg.Go(func() {
			probes[i] = Probe{Model: m}
			probes[i].Call, probes[i].Err = c.probe(ctx, m)
		})
	}
	wg.Wait()
	return probes
}

func (c *Client) probe(ctx context.Context, model string) (Call, error) {
	name, err := json.Marshal(model)
	if err != nil {
		return Call{}, fmt.Errorf("encode the model's name: %w", err)
	}
	req, err := c.p.Check(fmt.Appendf(nil, probeRequest, name, probeTokens))
	if err != nil {
		return Call{}, err
	}
	call, err := c.Forward(ctx, req)
	if err != nil {
		return Call{}, err
	}
	var msg struct {
		Content []struct {
			Type  string         `json:"type"`
			Name  string         `json:"name"`
			Input map[string]any `json:"input"`
		} `json:"content"`
	}
	if err := json.Unmarshal(call.Reply, &msg); err != nil {
		return call, fmt.Errorf("%w: its reply is not a message", ErrNoTools)
	}
	for _, b := range msg.Content {
		if b.Type == "tool_use" && b.Name == "click" && b.Input["name"] == "Sign in" {
			return call, nil
		}
	}
	return call, ErrNoTools
}
