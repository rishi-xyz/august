package api

import (
	"context"
	"errors"
	"net/http"

	"github.com/google/uuid"

	"github.com/august-dev/august/backend/internal/org"
	"github.com/august-dev/august/backend/internal/rbac"
	"github.com/august-dev/august/backend/internal/store"
)

// CreateOrg creates an org owned by the caller.
func (s *Server) CreateOrg(ctx context.Context, req CreateOrgRequestObject) (CreateOrgResponseObject, error) {
	id, err := identity(ctx)
	if err != nil {
		return nil, err
	}
	o, err := s.Orgs.Create(ctx, id.User.ID, req.Body.Slug, req.Body.Name)
	if err != nil {
		return nil, orgProblem(err)
	}
	return CreateOrg201JSONResponse(toOrg(o, store.MemberRoleOwner)), nil
}

// GetOrg returns the org with the caller's role and capabilities.
func (s *Server) GetOrg(ctx context.Context, _ GetOrgRequestObject) (GetOrgResponseObject, error) {
	a, err := access(ctx)
	if err != nil {
		return nil, err
	}
	return GetOrg200JSONResponse(toOrg(a.Org, a.Role)), nil
}

// UpdateOrg renames the org.
func (s *Server) UpdateOrg(ctx context.Context, req UpdateOrgRequestObject) (UpdateOrgResponseObject, error) {
	a, err := access(ctx)
	if err != nil {
		return nil, err
	}
	o, err := s.Orgs.Rename(ctx, a, req.Body.Name)
	if err != nil {
		return nil, orgProblem(err)
	}
	return UpdateOrg200JSONResponse(toOrg(o, a.Role)), nil
}

// ListMembers lists the org's members.
func (s *Server) ListMembers(ctx context.Context, _ ListMembersRequestObject) (ListMembersResponseObject, error) {
	a, err := access(ctx)
	if err != nil {
		return nil, err
	}
	rows, err := s.Store.ListMembers(ctx, a.Org.ID)
	if err != nil {
		return nil, err
	}
	out := make(ListMembers200JSONResponse, len(rows))
	for i, r := range rows {
		out[i] = Member{User: toUser(r.User), Role: MemberRole(r.Role), JoinedAt: r.JoinedAt}
	}
	return out, nil
}

// UpdateMember changes a member's role.
func (s *Server) UpdateMember(ctx context.Context, req UpdateMemberRequestObject) (UpdateMemberResponseObject, error) {
	a, id, err := accessAndIdentity(ctx)
	if err != nil {
		return nil, err
	}
	role := store.MemberRole(req.Body.Role)
	if !role.Valid() {
		return nil, problem(http.StatusBadRequest, "unknown role")
	}
	if err := s.Orgs.ChangeRole(ctx, a, id, req.UserId, role); err != nil {
		return nil, orgProblem(err)
	}
	return UpdateMember204Response{}, nil
}

// RemoveMember takes a member out of the org.
func (s *Server) RemoveMember(ctx context.Context, req RemoveMemberRequestObject) (RemoveMemberResponseObject, error) {
	a, id, err := accessAndIdentity(ctx)
	if err != nil {
		return nil, err
	}
	if err := s.Orgs.Remove(ctx, a, id, req.UserId); err != nil {
		return nil, orgProblem(err)
	}
	return RemoveMember204Response{}, nil
}

// accessAndIdentity returns the caller's org access and user ID.
func accessAndIdentity(ctx context.Context) (rbac.Access, uuid.UUID, error) {
	a, err := access(ctx)
	if err != nil {
		return rbac.Access{}, uuid.Nil, err
	}
	id, err := identity(ctx)
	return a, id.User.ID, err
}

// orgProblem maps org errors to problem responses.
func orgProblem(err error) error {
	switch {
	case errors.Is(err, org.ErrInvalidSlug), errors.Is(err, org.ErrInvalidName):
		return problem(http.StatusBadRequest, err.Error())
	case errors.Is(err, org.ErrSlugTaken), errors.Is(err, org.ErrLastOwner):
		return problem(http.StatusConflict, err.Error())
	case errors.Is(err, org.ErrForbidden):
		return problem(http.StatusForbidden, err.Error())
	case errors.Is(err, org.ErrNotMember):
		return problem(http.StatusNotFound, err.Error())
	}
	return err
}

// toOrg maps an org and the caller's role to the API shape.
func toOrg(o store.Org, role store.MemberRole) Org {
	caps := rbac.Capabilities(role)
	out := Org{Id: o.ID, Slug: o.Slug, Name: o.Name, Plan: OrgPlan(o.Plan), Role: MemberRole(role), Capabilities: make([]Capability, len(caps))}
	for i, c := range caps {
		out.Capabilities[i] = Capability(c)
	}
	return out
}
