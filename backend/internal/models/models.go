// Package models stores which AI models an org's cloud runs use (checklist
// 4.10): a provider, the org's own API key, and the model and price for each
// purpose. An org that chose nothing uses August's default provider
// (config.LLM). The key is write-only for people.
package models

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/august-dev/august/backend/internal/ratelimit"
	"github.com/august-dev/august/backend/internal/secrets"
	"github.com/august-dev/august/backend/internal/store"

	"github.com/august-dev/august/runner/llm"
)

// Limits.
const (
	// checkMax bounds how often an org may check its models in checkWindow.
	checkMax    = 20
	checkWindow = time.Hour
	// checkTimeout ends a check before the API's own write timeout does.
	checkTimeout = 45 * time.Second
	// maxKey bounds an API key.
	maxKey = 1000
)

// Errors, besides llm.ErrSettings and ratelimit.ErrLimited.
var (
	// ErrNone means the org uses August's default.
	ErrNone = errors.New("this org uses August's models")
	// ErrKeyAgain asks for the key when it would go to another address.
	ErrKeyAgain = errors.New("enter the API key again: a stored key is only sent to the provider it was entered for")
)

// Service stores orgs' choices and builds their clients.
type Service struct {
	store   *store.Store
	secrets *secrets.Service
	limit   *ratelimit.Limiter
	// allowPrivate lets providers be on this machine or network.
	allowPrivate bool
}

// Options configure a Service.
type Options struct {
	Store   *store.Store
	Secrets *secrets.Service
	// AllowPrivate accepts plain http and private addresses, such as Ollama
	// on a developer's machine. Local development only: anywhere else an
	// org could make the control plane call its internal network.
	AllowPrivate bool
}

// New returns a Service.
func New(o Options) *Service {
	return &Service{
		store: o.Store, secrets: o.Secrets, allowPrivate: o.AllowPrivate,
		limit: ratelimit.New(o.Store, "models-check", checkMax, checkWindow),
	}
}

// Get returns an org's choice, or ErrNone.
func (s *Service) Get(ctx context.Context, orgID uuid.UUID) (*llm.Provider, store.OrgModel, error) {
	row, err := s.store.GetOrgModels(ctx, orgID)
	if errors.Is(err, store.ErrNotFound) {
		return nil, row, ErrNone
	}
	if err != nil {
		return nil, row, fmt.Errorf("load the org's models: %w", err)
	}
	p, err := s.provider(ctx, row)
	return p, row, err
}

// provider is row's provider, with its key.
func (s *Service) provider(ctx context.Context, row store.OrgModel) (*llm.Provider, error) {
	set := llm.Settings{Provider: row.Provider, BaseURL: row.BaseUrl, Model: row.Model}
	if err := errors.Join(json.Unmarshal(row.Models, &set.Models), json.Unmarshal(row.Prices, &set.Prices)); err != nil {
		return nil, fmt.Errorf("decode the org's models: %w", err)
	}
	if row.KeyCiphertext != nil {
		key, err := s.secrets.OpenForOrg(ctx, row.OrgID, keyPlace(row.Provider, row.BaseUrl), row.KeyCiphertext)
		if err != nil {
			return nil, fmt.Errorf("decrypt the org's model key: %w", err)
		}
		set.Key = string(key)
	}
	p, err := llm.NewProvider(set)
	if err != nil {
		return nil, fmt.Errorf("the org's stored models: %w", err)
	}
	return p, nil
}

// keyPlace binds a stored key to where it is sent, so that no change to the
// row alone can send it elsewhere.
func keyPlace(provider, baseURL string) string { return "model key " + provider + " " + baseURL }

// storedKey is the key an org already gave for the address in set, or "".
//
// SECURITY: it is never used for another address. Otherwise anyone who may
// change the settings could read a key they cannot see, by sending it to a
// server of their own.
func (s *Service) storedKey(ctx context.Context, orgID uuid.UUID, set llm.Settings) (string, error) {
	old, row, err := s.Get(ctx, orgID)
	switch {
	case errors.Is(err, ErrNone):
		return "", nil
	case err != nil:
		return "", err
	case row.KeyCiphertext == nil || row.Provider != set.Provider:
		return "", nil
	case row.BaseUrl != set.BaseURL:
		return "", ErrKeyAgain
	}
	return old.Settings().Key, nil
}

// Put stores an org's choice. An empty key keeps the stored one, unless the
// provider or its address changes.
func (s *Service) Put(ctx context.Context, orgID, user uuid.UUID, set llm.Settings) (*llm.Provider, store.OrgModel, error) {
	if len(set.Key) > maxKey {
		return nil, store.OrgModel{}, fmt.Errorf("%w: an API key has at most %d characters", llm.ErrSettings, maxKey)
	}
	if set.Key == "" {
		var err error
		if set.Key, err = s.storedKey(ctx, orgID, set); err != nil {
			return nil, store.OrgModel{}, err
		}
	}
	p, err := llm.NewProvider(set)
	if err != nil {
		return nil, store.OrgModel{}, err
	}
	if err := s.checkAddress(p); err != nil {
		return nil, store.OrgModel{}, err
	}
	params := store.PutOrgModelsParams{OrgID: orgID, Provider: set.Provider, BaseUrl: set.BaseURL, Model: set.Model, UpdatedBy: &user}
	if params.Models, err = json.Marshal(set.Models); err != nil {
		return nil, store.OrgModel{}, fmt.Errorf("encode the models: %w", err)
	}
	if params.Prices, err = json.Marshal(set.Prices); err != nil {
		return nil, store.OrgModel{}, fmt.Errorf("encode the prices: %w", err)
	}
	var row store.OrgModel
	err = s.store.WithTx(ctx, func(tx *store.Tx) error {
		if set.Key != "" {
			if params.KeyCiphertext, err = s.secrets.SealForOrg(ctx, tx, orgID, keyPlace(set.Provider, set.BaseURL), []byte(set.Key)); err != nil {
				return err
			}
		}
		if row, err = tx.PutOrgModels(ctx, params); err != nil {
			return fmt.Errorf("store the org's models: %w", err)
		}
		return nil
	})
	return p, row, err
}

// Delete returns an org to August's default and forgets its key.
func (s *Service) Delete(ctx context.Context, orgID uuid.UUID) error {
	if err := s.store.DeleteOrgModels(ctx, orgID); err != nil {
		return fmt.Errorf("delete the org's models: %w", err)
	}
	return nil
}

// ForOrg is the client for an org's own provider, or ErrNone.
func (s *Service) ForOrg(ctx context.Context, orgID uuid.UUID) (*llm.Client, error) {
	p, _, err := s.Get(ctx, orgID)
	if err != nil {
		return nil, err
	}
	return s.client(p), nil
}

// Check asks each of the org's models for one small tool call. The org pays
// its provider for them; besides ErrNone it returns ratelimit.ErrLimited.
func (s *Service) Check(ctx context.Context, orgID uuid.UUID) ([]llm.Probe, error) {
	c, err := s.ForOrg(ctx, orgID)
	if err != nil {
		return nil, err
	}
	if err := s.limit.Allow(ctx, orgID.String()); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, checkTimeout)
	defer cancel()
	return c.ProbeModels(ctx), nil
}
