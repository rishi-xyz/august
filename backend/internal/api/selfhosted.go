package api

import (
	"context"
	"errors"
	"net/http"

	"github.com/august-dev/august/backend/internal/selfhosted"
	"github.com/august-dev/august/backend/internal/store"
)

// ListAPITokens lists the org's API tokens that are not revoked.
func (s *Server) ListAPITokens(ctx context.Context, _ ListAPITokensRequestObject) (ListAPITokensResponseObject, error) {
	a, err := access(ctx)
	if err != nil {
		return nil, err
	}
	ts, err := s.SelfHosted.List(ctx, a.Org.ID)
	if err != nil {
		return nil, err
	}
	out := make(ListAPITokens200JSONResponse, len(ts))
	for i, t := range ts {
		out[i] = toAPIToken(t)
	}
	return out, nil
}

// CreateAPIToken creates a runner token and shows its secret once.
func (s *Server) CreateAPIToken(ctx context.Context, req CreateAPITokenRequestObject) (CreateAPITokenResponseObject, error) {
	a, user, err := accessAndIdentity(ctx)
	if err != nil {
		return nil, err
	}
	t, secret, err := s.SelfHosted.Create(ctx, a, user, req.Body.Name)
	if err != nil {
		return nil, selfHostedProblem(err)
	}
	return CreateAPIToken201JSONResponse{
		Body: CreatedAPIToken{Token: toAPIToken(t), Secret: secret}, Headers: CreateAPIToken201ResponseHeaders{CacheControl: noStoreHeader()},
	}, nil
}

// RevokeAPIToken revokes a token.
func (s *Server) RevokeAPIToken(ctx context.Context, req RevokeAPITokenRequestObject) (RevokeAPITokenResponseObject, error) {
	a, err := access(ctx)
	if err != nil {
		return nil, err
	}
	if err := s.SelfHosted.Revoke(ctx, a.Org.ID, req.TokenId); err != nil {
		return nil, selfHostedProblem(err)
	}
	return RevokeAPIToken204Response{}, nil
}

// RegisterRunnerRun registers a self-hosted run with the guard's API token.
func (s *Server) RegisterRunnerRun(ctx context.Context, req RegisterRunnerRunRequestObject) (RegisterRunnerRunResponseObject, error) {
	t, ok := apiTokenFrom(ctx)
	if !ok {
		return nil, errors.New("api: no API token on registerRunnerRun")
	}
	b := req.Body
	reg, err := s.SelfHosted.Register(ctx, t, selfhosted.Run{
		Repo: b.Repo, HeadSHA: b.HeadSha, BaseSHA: b.BaseSha, Branch: b.Branch, Trigger: store.RunTrigger(b.Trigger), PRNumber: b.PrNumber,
	})
	if err != nil {
		return nil, selfHostedProblem(err)
	}
	return RegisterRunnerRun201JSONResponse{
		Body:    RegisteredRun{Run: toRun(store.GetRunViewRow{Run: reg.Run, RepoFullName: b.Repo}), RunToken: reg.RunToken, ExpiresAt: reg.ExpiresAt},
		Headers: RegisterRunnerRun201ResponseHeaders{CacheControl: noStoreHeader()},
	}, nil
}

// selfHostedProblem maps selfhosted errors to problems; others pass through.
func selfHostedProblem(err error) error {
	switch {
	case errors.Is(err, selfhosted.ErrInvalidName):
		return problem(http.StatusBadRequest, err.Error())
	case errors.Is(err, selfhosted.ErrNotFound), errors.Is(err, selfhosted.ErrNoRepo):
		return problem(http.StatusNotFound, err.Error())
	case errors.Is(err, selfhosted.ErrTooMany), errors.Is(err, selfhosted.ErrRepoOff):
		return problem(http.StatusConflict, err.Error())
	case errors.Is(err, selfhosted.ErrInvalid):
		return problem(http.StatusUnprocessableEntity, err.Error())
	case errors.Is(err, selfhosted.ErrLimited):
		return tooManyRequests(err, selfhosted.ErrLimited.Error())
	}
	return err
}

func toAPIToken(t store.ApiToken) APIToken {
	return APIToken{
		Id: t.ID, Name: t.Name, Prefix: t.Prefix, Scope: APITokenScope(t.Scope),
		CreatedBy: t.CreatedBy, CreatedAt: t.CreatedAt, LastUsedAt: t.LastUsedAt,
	}
}

// apiTokenKey is the context key for the API token the guard authenticated.
type apiTokenKey struct{}

func withAPIToken(ctx context.Context, t store.ApiToken) context.Context {
	return context.WithValue(ctx, apiTokenKey{}, t)
}

// apiTokenFrom returns the API token set by the guard.
func apiTokenFrom(ctx context.Context) (store.ApiToken, bool) {
	t, ok := ctx.Value(apiTokenKey{}).(store.ApiToken)
	return t, ok
}
