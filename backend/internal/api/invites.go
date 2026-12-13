package api

import (
	"context"
	"errors"
	"net/http"

	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/august-dev/august/backend/internal/auth"
	"github.com/august-dev/august/backend/internal/invite"
	"github.com/august-dev/august/backend/internal/store"
)

// ListInvites lists the org's open invites.
func (s *Server) ListInvites(ctx context.Context, _ ListInvitesRequestObject) (ListInvitesResponseObject, error) {
	a, err := access(ctx)
	if err != nil {
		return nil, err
	}
	rows, err := s.Invites.List(ctx, a.Org.ID)
	if err != nil {
		return nil, err
	}
	out := make(ListInvites200JSONResponse, len(rows))
	for i, r := range rows {
		out[i] = toInvite(r)
	}
	return out, nil
}

// CreateInvite invites an email address and queues the email.
func (s *Server) CreateInvite(ctx context.Context, req CreateInviteRequestObject) (CreateInviteResponseObject, error) {
	a, user, err := accessAndIdentity(ctx)
	if err != nil {
		return nil, err
	}
	inv, err := s.Invites.Create(ctx, a, user, string(req.Body.Email), store.MemberRole(req.Body.Role))
	if err != nil {
		return nil, inviteProblem(err)
	}
	return CreateInvite201JSONResponse(toInvite(inv)), nil
}

// RevokeInvite closes an open invite.
func (s *Server) RevokeInvite(ctx context.Context, req RevokeInviteRequestObject) (RevokeInviteResponseObject, error) {
	a, err := access(ctx)
	if err != nil {
		return nil, err
	}
	if err := s.Invites.Revoke(ctx, a, req.InviteId); err != nil {
		return nil, inviteProblem(err)
	}
	return RevokeInvite204Response{}, nil
}

// AcceptInvite joins the signed-in user to the invite's org.
func (s *Server) AcceptInvite(ctx context.Context, req AcceptInviteRequestObject) (AcceptInviteResponseObject, error) {
	id, err := identity(ctx)
	if err != nil {
		return nil, err
	}
	a, err := s.Invites.Accept(ctx, id.User, req.Body.Token)
	if err != nil {
		return nil, inviteProblem(err)
	}
	return AcceptInvite200JSONResponse(toOrg(a.Org, a.Role)), nil
}

// inviteProblem maps invite errors to problems; others pass through.
func inviteProblem(err error) error {
	switch {
	case errors.Is(err, auth.ErrInvalidEmail):
		return problem(http.StatusBadRequest, err.Error())
	case errors.Is(err, invite.ErrRole), errors.Is(err, invite.ErrWrongUser):
		return problem(http.StatusForbidden, err.Error())
	case errors.Is(err, invite.ErrNotFound), errors.Is(err, invite.ErrInvalid):
		return problem(http.StatusNotFound, err.Error())
	case errors.Is(err, invite.ErrAlreadyMember):
		return problem(http.StatusConflict, err.Error())
	case errors.Is(err, invite.ErrLimited):
		return tooManyRequests(err, invite.ErrLimited.Error())
	}
	return err
}

func toInvite(i store.Invite) Invite {
	return Invite{
		Id: i.ID, Email: openapi_types.Email(i.Email), Role: MemberRole(i.Role), InvitedBy: i.InvitedBy, CreatedAt: i.CreatedAt, ExpiresAt: i.ExpiresAt,
	}
}
