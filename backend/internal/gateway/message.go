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
	// Purpose picks the model (llm.PurposeModels).
	Purpose store.LlmPurpose
	System  string
	User    string
	// Schema is the answer's JSON Schema (structured outputs). It ignores
	// length and range limits, so the caller still checks the answer.
	Schema json.RawMessage
	// MaxTokens bounds the reply, thinking included.
	MaxTokens int
}

// Body is the Messages request asking p.
func (p Prompt) Body() ([]byte, error) {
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
	body, err := json.Marshal(struct {
		Model        string       `json:"model"`
		MaxTokens    int          `json:"max_tokens"`
		System       string       `json:"system"`
		OutputConfig outputConfig `json:"output_config"`
		Messages     []message    `json:"messages"`
	}{
		Model: llm.PurposeModels[string(p.Purpose)], MaxTokens: p.MaxTokens, System: p.System,
		OutputConfig: outputConfig{Effort: "medium", Format: format{Type: "json_schema", Schema: p.Schema}},
		Messages:     []message{{Role: "user", Content: p.User}},
	})
	if err != nil {
		return nil, fmt.Errorf("encode the request: %w", err)
	}
	return body, nil
}

// DecodeReply reads the JSON object in a Messages reply into out. The reply
// itself is read by field (the API may add fields); the model's JSON may
// hold only out's fields and nothing may follow it. Anything else is
// refused with ErrBadReply, never repaired.
func DecodeReply(reply []byte, out any) error {
	text, err := replyText(reply)
	if err != nil {
		return err
	}
	dec := json.NewDecoder(strings.NewReader(text))
	dec.DisallowUnknownFields()
	if err := dec.Decode(out); err != nil {
		return fmt.Errorf("%w: %w", ErrBadReply, err)
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return fmt.Errorf("%w: text after the object", ErrBadReply)
	}
	return nil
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
