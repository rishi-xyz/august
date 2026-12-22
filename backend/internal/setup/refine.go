package setup

import (
	"context"
	_ "embed" // the versioned prompt
	"encoding/json"
	"fmt"
	"strings"

	"github.com/august-dev/august/backend/internal/gateway"
	"github.com/august-dev/august/backend/internal/store"

	"github.com/august-dev/august/runner/config"
)

// promptVersion names the prompt file; change both together when the prompt
// changes, so logs say which one wrote a proposal.
const promptVersion = "propose_config_v1"

//go:embed prompts/propose_config_v1.md
var systemPrompt string

// Limits on a refined proposal.
const (
	// maxReplyTokens bounds the reply, thinking included.
	maxReplyTokens = 12_000
	maxNotes       = 40
	maxNoteText    = 400
)

// replySchema is the reply's JSON Schema.
var replySchema = json.RawMessage(`{"type":"object","properties":{` +
	`"config":{"type":"string","description":"The complete august.yml, as YAML text."},` +
	`"notes":{"type":"array","items":{"type":"object","properties":{` +
	`"field":{"type":"string","description":"The value's path, such as app.port."},` +
	`"reason":{"type":"string","description":"One short sentence, plain text."}},` +
	`"required":["field","reason"],"additionalProperties":false}}},` +
	`"required":["config","notes"],"additionalProperties":false}`)

// refined is a checked reply.
type refined struct {
	Config config.Config
	Notes  []Note
}

// refine asks the model to improve on detection's proposal.
func (s *Service) refine(ctx context.Context, row store.RepoSetup, d description) (refined, error) {
	body, err := request(d)
	if err != nil {
		return refined{}, err
	}
	reply, err := s.gateway.CallForRepo(ctx, row.OrgID, row.RepoID, store.LlmPurposeSetup, body)
	if err != nil {
		return refined{}, err
	}
	r, err := parseReply(reply)
	if err != nil {
		return refined{}, fmt.Errorf("%s: %w", promptVersion, err)
	}
	return r, nil
}

// request is the Messages request for d. Go's JSON encoder escapes <, > and
// &, so no file can close the <repository> tag around it.
func request(d description) ([]byte, error) {
	schema, err := json.Marshal(config.Schema(nil))
	if err != nil {
		return nil, fmt.Errorf("encode the august.yml schema: %w", err)
	}
	described, err := json.Marshal(d)
	if err != nil {
		return nil, fmt.Errorf("describe the repository: %w", err)
	}
	return gateway.Prompt{
		Purpose: store.LlmPurposeSetup, System: systemPrompt + string(schema), MaxTokens: maxReplyTokens,
		User: "<repository>\n" + string(described) + "\n</repository>", Schema: replySchema,
	}.Body()
}

// parseReply checks a reply. The file must pass the runner's own parser, and
// only the parsed values are kept: the dashboard shows them written out
// again, so nothing the model put in comments gets through.
func parseReply(reply []byte) (refined, error) {
	var out struct {
		Config string `json:"config"`
		Notes  []Note `json:"notes"`
	}
	if err := gateway.DecodeReply(reply, &out); err != nil {
		return refined{}, err
	}
	if len(out.Config) > config.MaxSize {
		return refined{}, fmt.Errorf("%w: the file is too long", gateway.ErrBadReply)
	}
	c, err := config.Parse("august.yml", []byte(out.Config))
	if err != nil {
		return refined{}, fmt.Errorf("%w: %w", gateway.ErrBadReply, err)
	}
	notes := make([]Note, 0, min(len(out.Notes), maxNotes))
	for _, n := range out.Notes[:min(len(out.Notes), maxNotes)] {
		n = Note{Field: cut(strings.TrimSpace(clean(n.Field)), 100), Reason: cut(strings.TrimSpace(clean(n.Reason)), maxNoteText)}
		if n.Field != "" && n.Reason != "" {
			notes = append(notes, n)
		}
	}
	return refined{Config: *c, Notes: notes}, nil
}
