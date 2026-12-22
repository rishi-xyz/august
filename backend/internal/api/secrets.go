package api

import (
	"context"
	"errors"
	"net/http"

	"github.com/august-dev/august/backend/internal/secrets"
)

// ListSecrets lists a repository's secrets by name; values are never returned.
func (s *Server) ListSecrets(ctx context.Context, req ListSecretsRequestObject) (ListSecretsResponseObject, error) {
	a, err := access(ctx)
	if err != nil {
		return nil, err
	}
	rows, err := s.Secrets.List(ctx, a.Org.ID, req.RepoId)
	if err != nil {
		return nil, secretsProblem(err)
	}
	out := make(ListSecrets200JSONResponse, len(rows))
	for i, r := range rows {
		out[i] = Secret{Name: r.Name, CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt}
	}
	return out, nil
}

// PutSecret adds a secret or replaces its value.
func (s *Server) PutSecret(ctx context.Context, req PutSecretRequestObject) (PutSecretResponseObject, error) {
	a, user, err := accessAndIdentity(ctx)
	if err != nil {
		return nil, err
	}
	if err := s.Secrets.Put(ctx, a.Org.ID, req.RepoId, user, req.Name, req.Body.Value); err != nil {
		return nil, secretsProblem(err)
	}
	return PutSecret204Response{}, nil
}

// DeleteSecret deletes a secret.
func (s *Server) DeleteSecret(ctx context.Context, req DeleteSecretRequestObject) (DeleteSecretResponseObject, error) {
	a, err := access(ctx)
	if err != nil {
		return nil, err
	}
	if err := s.Secrets.Delete(ctx, a.Org.ID, req.RepoId, req.Name); err != nil {
		return nil, secretsProblem(err)
	}
	return DeleteSecret204Response{}, nil
}

// secretsProblem maps secrets errors to problems; others pass through.
func secretsProblem(err error) error {
	switch {
	case errors.Is(err, secrets.ErrInvalid):
		return problem(http.StatusUnprocessableEntity, err.Error())
	case errors.Is(err, secrets.ErrNoRepo), errors.Is(err, secrets.ErrNotFound):
		return problem(http.StatusNotFound, err.Error())
	case errors.Is(err, secrets.ErrTooMany):
		return problem(http.StatusConflict, err.Error())
	}
	return err
}
