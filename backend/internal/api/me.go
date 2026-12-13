package api

import (
	"context"

	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/august-dev/august/backend/internal/store"
)

// GetMe returns the signed-in user, their orgs with roles, and the CSRF token.
func (s *Server) GetMe(ctx context.Context, _ GetMeRequestObject) (GetMeResponseObject, error) {
	id, err := identity(ctx)
	if err != nil {
		return nil, err
	}
	rows, err := s.Store.ListUserOrgs(ctx, id.User.ID)
	if err != nil {
		return nil, err
	}
	orgs := make([]OrgMembership, len(rows))
	for i, o := range rows {
		orgs[i] = OrgMembership{Id: o.ID, Slug: o.Slug, Name: o.Name, Role: MemberRole(o.Role)}
	}
	return GetMe200JSONResponse{User: toUser(id.User), Orgs: orgs, CsrfToken: id.CSRFToken()}, nil
}

// ListMySessions lists the signed-in user's active sessions.
func (s *Server) ListMySessions(ctx context.Context, _ ListMySessionsRequestObject) (ListMySessionsResponseObject, error) {
	id, err := identity(ctx)
	if err != nil {
		return nil, err
	}
	rows, err := s.Store.ListUserSessions(ctx, id.User.ID)
	if err != nil {
		return nil, err
	}
	out := make(ListMySessions200JSONResponse, len(rows))
	for i, r := range rows {
		out[i] = Session{
			Id: r.ID, Ip: &r.Ip, UserAgent: &r.UserAgent, CreatedAt: r.CreatedAt,
			LastSeenAt: r.LastSeenAt, ExpiresAt: r.ExpiresAt, Current: r.ID == id.Session.ID,
		}
	}
	return out, nil
}

// RevokeMySession signs one of the user's sessions out (204 even if it was already gone).
func (s *Server) RevokeMySession(ctx context.Context, req RevokeMySessionRequestObject) (RevokeMySessionResponseObject, error) {
	id, err := identity(ctx)
	if err != nil {
		return nil, err
	}
	if err := s.Auth.RevokeSession(ctx, id.User.ID, req.SessionId); err != nil {
		return nil, err
	}
	return RevokeMySession204Response{}, nil
}

// toUser maps a stored user to its API shape.
func toUser(u store.User) User {
	return User{Id: u.ID, Email: openapi_types.Email(u.Email), Name: u.Name, AvatarUrl: u.AvatarUrl}
}
