package gateway

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/august-dev/august/backend/internal/store"

	"github.com/august-dev/august/runner/llm"
)

// ErrBadReply is a reply that does not hold exactly the JSON object asked for.
var ErrBadReply = errors.New("unusable reply")

// Prompt is a single question whose answer is one JSON object.
type Prompt struct {
	// Purpose picks the model (llm.Provider.Models).
	Purpose store.LlmPurpose
	System  string
	User    string
	// Schema is the answer's JSON Schema (structured outputs). It ignores
	// length and range limits, so the caller still checks the answer.
	Schema json.RawMessage
	// MaxTokens bounds the reply, thinking included.
	MaxTokens int
}

// schemaPrompt asks for the answer's shape in words, for providers that do
// not enforce output_config.format.
const schemaPrompt = "\n\nAnswer with one JSON object and nothing else: no explanation and no Markdown. " +
	"It must match this JSON Schema:\n"

// Body is the Messages request asking to for p.
func (p Prompt) Body(to *llm.Provider) ([]byte, error) {
	type message struct {
		Role    string `json:"role"`
		Content string `json:"content"`
	}
	type format struct {
		Type   string          `json:"type"`
		Schema json.RawMessage `json:"schema"`
	}
	type outputConfig struct {
		Effort string `json:"effort"`
		Format format `json:"format"`
	}
	req := struct {
		Model        string        `json:"model"`
		MaxTokens    int           `json:"max_tokens"`
		System       string        `json:"system"`
		OutputConfig *outputConfig `json:"output_config,omitempty"`
		Messages     []message     `json:"messages"`
	}{
		Model: to.Models[string(p.Purpose)], MaxTokens: p.MaxTokens, System: p.System,
		Messages: []message{{Role: "user", Content: p.User}},
	}
	if to.Structured {
		req.OutputConfig = &outputConfig{Effort: "medium", Format: format{Type: "json_schema", Schema: p.Schema}}
	} else {
		req.System += schemaPrompt + string(p.Schema)
	}
	body, err := json.Marshal(req)
	if err != nil {
		return nil, fmt.Errorf("encode the request: %w", err)
	}
	return body, nil
}

// DecodeReply reads the JSON object in a Messages reply into out. The reply
// itself is read by field (the API may add fields); the model's JSON may
// hold only out's fields and nothing may follow it. One Markdown fence
// around the whole answer is taken off, since models without structured
// outputs often add it. Anything else is refused with ErrBadReply, never
// repaired.
func DecodeReply(reply []byte, out any) error {
	text, err := replyText(reply)
	if err != nil {
		return err
	}
	dec := json.NewDecoder(strings.NewReader(unfence(text)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(out); err != nil {
		return fmt.Errorf("%w: %w", ErrBadReply, err)
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return fmt.Errorf("%w: text after the object", ErrBadReply)
	}
	return nil
}

// unfence is text without the ``` or ```json fence around all of it, if any.
func unfence(text string) string {
	text = strings.TrimSpace(text)
	inner, ok := strings.CutPrefix(text, "```")
	if !ok {
		return text
	}
	if inner, ok = strings.CutSuffix(inner, "```"); !ok {
		return text
	}
	return strings.TrimPrefix(inner, "json")
}

// replyText is the one text block of a reply that finished normally (not
// cut short by max_tokens, nor refused).
func replyText(reply []byte) (string, error) {
	var msg struct {
		StopReason string `json:"stop_reason"`
		Content    []struct {
			Type string `json:"type"`
			Text string `json:"text"`
		} `json:"content"`
	}
	if err := json.Unmarshal(reply, &msg); err != nil {
		return "", fmt.Errorf("%w: not a message: %w", ErrBadReply, err)
	}
	if msg.StopReason != "end_turn" {
		return "", fmt.Errorf("%w: stopped for %q", ErrBadReply, msg.StopReason)
	}
	var text []string
	for _, c := range msg.Content {
		if c.Type == "text" {
			text = append(text, c.Text)
		}
	}
	if len(text) != 1 {
		return "", fmt.Errorf("%w: %d text blocks", ErrBadReply, len(text))
	}
	return text[0], nil
}
