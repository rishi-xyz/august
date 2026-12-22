package setup

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"

	"github.com/august-dev/august/backend/internal/orchestrator"
	"github.com/august-dev/august/backend/internal/store"
)

// Dry run errors.
var (
	ErrNoProposal    = errors.New("no proposal for this repository yet")
	ErrReplaced      = errors.New("this proposal was replaced or isn't ready; read the current one first")
	ErrDryRunStarted = errors.New("a dry run of this proposal is already going")
)

// DryRun queues a cloud run that boots the proposed august.yml, without the
// repository having it, at the commit the proposal was made from. It only
// boots: no tests, flows or scans, and so no model calls. Besides githubapp's
// errors it returns the errors above.
//
// SECURITY: the proposal may be the model's, and its commands run in the
// run's sandbox. So a person starts this, naming the proposal they have read
// (setupID): one that was replaced meanwhile is refused, and no job or model
// reply calls DryRun (.docs/rules/coding/ai-safety.md).
func (s *Service) DryRun(ctx context.Context, orgID, repoID, setupID uuid.UUID) (store.Run, error) {
	if _, err := s.github.ConnectedRepo(ctx, orgID, repoID); err != nil {
		return store.Run{}, err
	}
	var run store.Run
	err := s.store.WithTx(ctx, func(tx *store.Tx) error {
		row, err := tx.LockRepoSetup(ctx, store.LockRepoSetupParams{OrgID: orgID, RepoID: repoID})
		if errors.Is(err, store.ErrNotFound) {
			return ErrNoProposal
		}
		if err != nil {
			return fmt.Errorf("load the setup: %w", err)
		}
		if row.ID != setupID || row.Status != store.SetupStatusReady {
			return ErrReplaced
		}
		if row.DryRunID != nil {
			last, err := tx.GetRun(ctx, store.GetRunParams{OrgID: orgID, ID: *row.DryRunID})
			if err != nil {
				return fmt.Errorf("load the last dry run: %w", err)
			}
			if !orchestrator.Finished(last.Status) {
				return ErrDryRunStarted
			}
		}
		run, err = orchestrator.CreateRun(ctx, tx, s.jobs, store.CreateRunParams{
			OrgID: orgID, RepoID: repoID, Trigger: store.RunTriggerManual, Mode: store.RunModeCloud,
			HeadSha: *row.HeadSha, Branch: row.Branch, DryRunConfig: &row.Config,
		})
		if err != nil {
			return err
		}
		return tx.SetSetupDryRun(ctx, store.SetSetupDryRunParams{DryRunID: &run.ID, OrgID: orgID, ID: row.ID})
	})
	return run, err
}
