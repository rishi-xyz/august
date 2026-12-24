package upload

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"

	"github.com/august-dev/august/runner/client"
)

// errAnswer is an answer that does not fit the request.
var errAnswer = errors.New("unexpected answer")

// Flows lists the repository's approved flow versions, which the run
// replays (.docs/03-architecture/api.md#flows-built-in-44).
func (s *Session) Flows(ctx context.Context) ([]client.ReplayFlow, error) {
	resp, err := s.api.ListRunnerFlowsWithResponse(ctx, s.Run)
	if err != nil {
		return nil, fmt.Errorf("list approved flows: %w", err)
	}
	if resp.JSON200 == nil {
		return nil, refused("list approved flows", resp.StatusCode(), resp.Body)
	}
	return resp.JSON200.Flows, nil
}

// FlowRun records one replayed flow, step by step; its screenshots must be
// artifacts this Session uploaded.
func (s *Session) FlowRun(ctx context.Context, r client.FlowRunReport) error {
	key := newKey()
	resp, err := s.api.PostRunnerFlowRunWithResponse(ctx, s.Run, &client.PostRunnerFlowRunParams{IdempotencyKey: &key}, r)
	if err != nil {
		return fmt.Errorf("record a flow run: %w", err)
	}
	if resp.JSON201 == nil {
		return refused("record a flow run", resp.StatusCode(), resp.Body)
	}
	return nil
}

// Drafts saves explored flows as drafts, which wait for a person's review,
// and returns the version each became, in order.
func (s *Session) Drafts(ctx context.Context, drafts []client.FlowDraft) ([]client.FlowVersion, error) {
	if len(drafts) == 0 {
		return nil, nil
	}
	key := newKey()
	resp, err := s.api.PostRunnerFlowDraftsWithResponse(ctx, s.Run, &client.PostRunnerFlowDraftsParams{IdempotencyKey: &key},
		client.FlowDrafts{Drafts: drafts})
	if err != nil {
		return nil, fmt.Errorf("save flow drafts: %w", err)
	}
	if resp.JSON200 == nil {
		return nil, refused("save flow drafts", resp.StatusCode(), resp.Body)
	}
	if got := len(resp.JSON200.Versions); got != len(drafts) {
		return nil, fmt.Errorf("save flow drafts: %w: %d versions for %d drafts", errAnswer, got, len(drafts))
	}
	return resp.JSON200.Versions, nil
}

// Healed proposes a healed version of the approved version it healed. It
// waits for a person's review like a draft: nothing approves it here.
func (s *Session) Healed(ctx context.Context, version uuid.UUID, h client.HealedVersion) error {
	key := newKey()
	resp, err := s.api.PostRunnerHealedVersionWithResponse(ctx, s.Run, version, &client.PostRunnerHealedVersionParams{IdempotencyKey: &key}, h)
	if err != nil {
		return fmt.Errorf("propose a healed version: %w", err)
	}
	if resp.JSON200 == nil {
		return refused("propose a healed version", resp.StatusCode(), resp.Body)
	}
	return nil
}
