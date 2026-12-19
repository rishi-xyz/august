// Package selfhosted serves self-hosted runners (checklist 6.3,
// .docs/03-architecture/api.md#auth): org API tokens, which an admin
// creates, lists and revokes, and the registration of a run with one. A
// registered run gets an ordinary run token, so the rest of the runner
// protocol (events, artifacts, results) is the cloud runner's, unchanged.
package selfhosted

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/august-dev/august/backend/internal/jobs"
	"github.com/august-dev/august/backend/internal/orchestrator"
	"github.com/august-dev/august/backend/internal/ratelimit"
	"github.com/august-dev/august/backend/internal/rbac"
	"github.com/august-dev/august/backend/internal/store"
	"github.com/august-dev/august/backend/internal/token"

	"github.com/august-dev/august/runner/upload"
)

// Errors.
var (
	// ErrInvalidName is a token name that is empty or too long.
	ErrInvalidName = errors.New("name must be 1–100 characters")
	// ErrTooMany means the org holds MaxTokens tokens that are not revoked.
	ErrTooMany = fmt.Errorf("an org may hold %d API tokens; revoke one first", MaxTokens)
	// ErrNotFound is a token that does not exist in the org or is revoked.
	ErrNotFound = errors.New("no such API token")
	// ErrUnauthenticated is a missing, malformed, unknown or revoked token.
	ErrUnauthenticated = errors.New("invalid or revoked API token")
	// ErrNoRepo is a repository that is not connected to the token's org.
	ErrNoRepo = errors.New("no such repository in this org")
	// ErrRepoOff means runs are turned off for the repository.
	ErrRepoOff = errors.New("runs are off for this repository")
	// ErrInvalid is a registration whose fields do not fit together.
	ErrInvalid = errors.New("invalid run")
	// ErrLimited means the token registered too many runs lately.
	ErrLimited = errors.New("too many runs registered with this token; try again later")
)

// shownPrefix is how much of a secret is kept in clear: upload.TokenPrefix
// and 8 characters (48 of its 256 random bits), to tell tokens apart.
const shownPrefix = len(upload.TokenPrefix) + 8

// MaxTokens caps an org's tokens that are not revoked.
const MaxTokens = 50

// Registrations per token in each registerWindow: a busy CI with matrix
// jobs registers a few runs a minute.
const (
	registerMax    = 60
	registerWindow = 10 * time.Minute
)

// Service manages API tokens and registers self-hosted runs.
type Service struct {
	store      *store.Store
	jobs       jobs.Enqueuer
	runTimeout time.Duration
	registers  *ratelimit.Limiter
}

// New returns a Service. runTimeout is config.Config.RunTimeout, which
// bounds a registered run's token as it does a cloud run's.
func New(s *store.Store, q jobs.Enqueuer, runTimeout time.Duration) *Service {
	return &Service{
		store: s, jobs: q, runTimeout: runTimeout,
		registers: ratelimit.New(s, "runner-register", registerMax, registerWindow),
	}
}

// Create makes a runner token named name in a's org for user and returns it
// with its secret, which is never available again. The caller has
// rbac.ManageTokens (checked by the API guard).
func (s *Service) Create(ctx context.Context, a rbac.Access, user uuid.UUID, name string) (store.ApiToken, string, error) {
	rand, _ := token.New()
	secret := upload.TokenPrefix + rand // stored as the hash of the whole secret
	var t store.ApiToken
	err := s.store.WithTx(ctx, func(tx *store.Tx) error {
		n, err := tx.CountApiTokens(ctx, a.Org.ID)
		if err != nil {
			return fmt.Errorf("count tokens: %w", err)
		}
		if n >= MaxTokens {
			return ErrTooMany
		}
		t, err = tx.CreateApiToken(ctx, store.CreateApiTokenParams{
			OrgID: a.Org.ID, Name: strings.TrimSpace(name), Scope: store.ApiTokenScopeRunner,
			Prefix: secret[:shownPrefix], TokenHash: token.Hash(secret), CreatedBy: &user,
		})
		if store.IsCheckViolation(err) {
			return ErrInvalidName
		}
		return err
	})
	if err != nil {
		return store.ApiToken{}, "", err
	}
	return t, secret, nil
}

// List returns the org's tokens that are not revoked, newest first.
func (s *Service) List(ctx context.Context, orgID uuid.UUID) ([]store.ApiToken, error) {
	ts, err := s.store.ListApiTokens(ctx, orgID)
	if err != nil {
		return nil, fmt.Errorf("list tokens: %w", err)
	}
	return ts, nil
}

// Revoke stops a token from working at once.
func (s *Service) Revoke(ctx context.Context, orgID, id uuid.UUID) error {
	n, err := s.store.RevokeApiToken(ctx, store.RevokeApiTokenParams{OrgID: orgID, ID: id})
	if err != nil {
		return fmt.Errorf("revoke token: %w", err)
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

// Authenticate returns the runner token secret belongs to, marking it used.
func (s *Service) Authenticate(ctx context.Context, secret string) (store.ApiToken, error) {
	if upload.CheckToken(secret) != nil {
		return store.ApiToken{}, ErrUnauthenticated
	}
	t, err := s.store.UseApiToken(ctx, store.UseApiTokenParams{TokenHash: token.Hash(secret), Scope: store.ApiTokenScopeRunner})
	if errors.Is(err, store.ErrNotFound) {
		return store.ApiToken{}, ErrUnauthenticated
	}
	if err != nil {
		return store.ApiToken{}, fmt.Errorf("load API token: %w", err)
	}
	return t, nil
}

// Run is what a self-hosted runner registers.
type Run struct {
	// Repo is owner/name, a repository connected to the token's org.
	Repo     string
	HeadSHA  string
	BaseSHA  *string
	Branch   string
	Trigger  store.RunTrigger
	PRNumber *int32
}

// maxBranch caps a branch name, as api/openapi.yaml states.
const maxBranch = 255

// check validates what the database does not: the commit SHAs and the
// pull request number are checked by its constraints.
func (r Run) check() error {
	switch {
	case !r.Trigger.Valid():
		return fmt.Errorf("%w: unknown trigger %q", ErrInvalid, r.Trigger)
	case (r.Trigger == store.RunTriggerPullRequest) != (r.PRNumber != nil):
		return fmt.Errorf("%w: pr_number is required exactly when trigger is pull_request", ErrInvalid)
	case r.Branch == "" || len(r.Branch) > maxBranch:
		return fmt.Errorf("%w: branch must be 1–%d bytes", ErrInvalid, maxBranch)
	}
	return nil
}

// Registered is a registered run and its run token.
type Registered struct {
	Run       store.Run
	RunToken  string
	ExpiresAt time.Time
}

// Register creates a self-hosted run for t's org, already booting, and
// mints its run token. The run never uses August's LLM key: the gateway
// refuses self-hosted runs.
func (s *Service) Register(ctx context.Context, t store.ApiToken, r Run) (Registered, error) {
	if err := s.registers.Allow(ctx, t.ID.String()); err != nil {
		if errors.Is(err, ratelimit.ErrLimited) {
			return Registered{}, fmt.Errorf("%w: %w", ErrLimited, err)
		}
		return Registered{}, err
	}
	if err := r.check(); err != nil {
		return Registered{}, err
	}
	repo, err := s.store.GetRepoByName(ctx, store.GetRepoByNameParams{OrgID: t.OrgID, FullName: r.Repo})
	if errors.Is(err, store.ErrNotFound) {
		return Registered{}, ErrNoRepo
	}
	if err != nil {
		return Registered{}, fmt.Errorf("load repo: %w", err)
	}
	if !repo.Enabled {
		return Registered{}, ErrRepoOff
	}
	var out Registered
	err = s.store.WithTx(ctx, func(tx *store.Tx) error {
		run, err := orchestrator.RegisterSelfHosted(ctx, tx, s.jobs, store.CreateRunParams{
			OrgID: t.OrgID, RepoID: repo.ID, Trigger: r.Trigger, PrNumber: r.PRNumber,
			HeadSha: r.HeadSHA, BaseSha: r.BaseSHA, Branch: r.Branch,
		})
		if err != nil {
			return err
		}
		tok, expires, err := orchestrator.MintToken(ctx, tx.Queries, run, s.runTimeout)
		out = Registered{Run: run, RunToken: tok, ExpiresAt: expires}
		return err
	})
	if store.IsCheckViolation(err) {
		return Registered{}, fmt.Errorf("%w: %s", ErrInvalid, store.ViolatedConstraint(err))
	}
	return out, err
}
