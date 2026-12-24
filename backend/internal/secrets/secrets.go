// Package secrets stores repositories' secrets (checklist 5.7): the values
// august.yml names, which a cloud run's app and tests get as environment
// variables. Values are write-only for people; only a run's own runner
// reads them (Service.ForRun).
//
// Envelope encryption: each org has a random data key, stored wrapped by
// the key in AUGUST_SECRETS_KEY, so a copy of the database alone reveals
// nothing (threat T13). In the cloud a KMS takes over the wrapping.
package secrets

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/august-dev/august/backend/internal/store"

	runnerconfig "github.com/august-dev/august/runner/config"
)

// Limits per repository.
const (
	// MaxValueBytes bounds a value: room for keys and certificates.
	MaxValueBytes = 32 << 10
	// MaxSecrets bounds how many a repository has.
	MaxSecrets = 100
)

// Errors.
var (
	// ErrInvalid is a name or a value that cannot be stored.
	ErrInvalid = errors.New("invalid secret")
	// ErrNoRepo is a repository that is not in the org.
	ErrNoRepo = errors.New("no such repository")
	// ErrNotFound is a secret the repository does not have.
	ErrNotFound = errors.New("no such secret")
	// ErrTooMany means the repository has MaxSecrets secrets.
	ErrTooMany = fmt.Errorf("a repository may have %d secrets; delete one first", MaxSecrets)
)

// Service stores secrets and gives them to runs.
type Service struct {
	store *store.Store
	wrap  key
}

// New returns a Service whose data keys are wrapped by wrappingKey
// (config.Config.SecretsKey, KeyBytes long).
func New(s *store.Store, wrappingKey []byte) (*Service, error) {
	k, err := newKey(wrappingKey)
	if err != nil {
		return nil, fmt.Errorf("secrets: %w", err)
	}
	return &Service{store: s, wrap: k}, nil
}

// Put sets a secret of a repository, replacing its value if it exists.
func (s *Service) Put(ctx context.Context, orgID, repoID, user uuid.UUID, name, value string) error {
	if err := check(name, value); err != nil {
		return err
	}
	if err := s.repo(ctx, orgID, repoID); err != nil {
		return err
	}
	return s.store.WithTx(ctx, func(tx *store.Tx) error {
		n, err := tx.CountOtherSecrets(ctx, store.CountOtherSecretsParams{OrgID: orgID, RepoID: repoID, Name: name})
		if err != nil {
			return fmt.Errorf("count secrets: %w", err)
		}
		if n >= MaxSecrets {
			return ErrTooMany
		}
		sealed, err := s.SealForOrg(ctx, tx, orgID, secretPlace(orgID, repoID, name), []byte(value))
		if err != nil {
			return err
		}
		if err := tx.PutSecret(ctx, store.PutSecretParams{
			OrgID: orgID, RepoID: repoID, Name: name, UpdatedBy: &user,
			Ciphertext: sealed,
		}); err != nil {
			return fmt.Errorf("store the secret: %w", err)
		}
		return nil
	})
}

// check refuses what could not be an environment variable. Errors never
// quote the value.
func check(name, value string) error {
	switch {
	case !runnerconfig.ValidSecretName(name):
		return fmt.Errorf("%w: a name has capital letters, digits and underscores, starts with a letter and has at most 128 characters", ErrInvalid)
	case value == "":
		return fmt.Errorf("%w: the value is empty", ErrInvalid)
	case len(value) > MaxValueBytes:
		return fmt.Errorf("%w: the value is over %d KB", ErrInvalid, MaxValueBytes>>10)
	case !utf8.ValidString(value) || strings.ContainsRune(value, 0):
		return fmt.Errorf("%w: the value must be text; encode binary data, for example as base64", ErrInvalid)
	}
	return nil
}

// List returns a repository's secrets by name, without values.
func (s *Service) List(ctx context.Context, orgID, repoID uuid.UUID) ([]store.ListSecretsRow, error) {
	if err := s.repo(ctx, orgID, repoID); err != nil {
		return nil, err
	}
	rows, err := s.store.ListSecrets(ctx, store.ListSecretsParams{OrgID: orgID, RepoID: repoID})
	if err != nil {
		return nil, fmt.Errorf("list secrets: %w", err)
	}
	return rows, nil
}

// Delete removes a secret.
func (s *Service) Delete(ctx context.Context, orgID, repoID uuid.UUID, name string) error {
	n, err := s.store.DeleteSecret(ctx, store.DeleteSecretParams{OrgID: orgID, RepoID: repoID, Name: name})
	if err != nil {
		return fmt.Errorf("delete the secret: %w", err)
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

// ForRun returns the secrets a run may use, by name.
//
// SECURITY: a run from a fork gets none, since anyone can open a pull
// request from one (threat T5), and neither does a self-hosted run, whose
// secrets are the customer's own, on their runner (T21).
func (s *Service) ForRun(ctx context.Context, run store.Run) (map[string]string, error) {
	out := map[string]string{}
	if run.FromFork || run.Mode != store.RunModeCloud {
		return out, nil
	}
	rows, err := s.store.ReadSecrets(ctx, store.ReadSecretsParams{OrgID: run.OrgID, RepoID: run.RepoID})
	if err != nil {
		return nil, fmt.Errorf("read secrets: %w", err)
	}
	if len(rows) == 0 {
		return out, nil
	}
	k, err := s.orgKey(ctx, s.store.Queries, run.OrgID)
	if err != nil {
		return nil, err
	}
	for _, r := range rows {
		v, err := k.open(r.Ciphertext, secretPlace(run.OrgID, run.RepoID, r.Name))
		if err != nil {
			return nil, fmt.Errorf("decrypt the secret %s: %w", r.Name, err)
		}
		out[r.Name] = string(v)
	}
	return out, nil
}

// SealForOrg encrypts value with the org's data key, which it makes if there
// is none. It opens only for the same org and place, a text that names what
// the value is and must not change.
func (s *Service) SealForOrg(ctx context.Context, tx *store.Tx, orgID uuid.UUID, place string, value []byte) ([]byte, error) {
	wrapped := s.wrap.seal(newDataKey(), keyPlace(orgID))
	if err := tx.AddOrgKey(ctx, store.AddOrgKeyParams{OrgID: orgID, KeyID: s.wrap.id, WrappedKey: wrapped}); err != nil {
		return nil, fmt.Errorf("store the org's key: %w", err)
	}
	k, err := s.orgKey(ctx, tx.Queries, orgID)
	if err != nil {
		return nil, err
	}
	return k.seal(value, place), nil
}

// OpenForOrg decrypts what SealForOrg returned for the same org and place.
func (s *Service) OpenForOrg(ctx context.Context, orgID uuid.UUID, place string, sealed []byte) ([]byte, error) {
	k, err := s.orgKey(ctx, s.store.Queries, orgID)
	if err != nil {
		return nil, err
	}
	return k.open(sealed, place)
}

// orgKey loads and unwraps an org's data key.
func (s *Service) orgKey(ctx context.Context, q *store.Queries, orgID uuid.UUID) (key, error) {
	row, err := q.GetOrgKey(ctx, orgID)
	if err != nil {
		return key{}, fmt.Errorf("load the org's key: %w", err)
	}
	return s.dataKey(row)
}

// dataKey unwraps an org's data key.
func (s *Service) dataKey(row store.OrgKey) (key, error) {
	if row.KeyID != s.wrap.id {
		return key{}, fmt.Errorf("%w (its ID is %s, the configured one's %s)", errKey, row.KeyID, s.wrap.id)
	}
	b, err := s.wrap.open(row.WrappedKey, keyPlace(row.OrgID))
	if err != nil {
		return key{}, fmt.Errorf("unwrap the org's key: %w", err)
	}
	return newKey(b)
}

// repo checks that the repository is in the org.
func (s *Service) repo(ctx context.Context, orgID, repoID uuid.UUID) error {
	_, err := s.store.GetRepo(ctx, store.GetRepoParams{OrgID: orgID, ID: repoID})
	if errors.Is(err, store.ErrNotFound) {
		return ErrNoRepo
	}
	if err != nil {
		return fmt.Errorf("load the repository: %w", err)
	}
	return nil
}
