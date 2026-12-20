// Package org manages organizations and their members. Authorization rules
// come from package rbac; this package applies them inside transactions so
// that concurrent changes cannot leave an org without an owner.
package org

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/google/uuid"

	"github.com/august-dev/august/backend/internal/rbac"
	"github.com/august-dev/august/backend/internal/store"
)

// Errors returned to the API layer.
var (
	ErrInvalidSlug = errors.New("slug must be 1–40 characters of a–z, 0–9 and '-', not starting or ending with '-', and not reserved")
	ErrInvalidName = errors.New("name must be 1–100 characters")
	ErrSlugTaken   = errors.New("that slug is taken")
	ErrNotMember   = errors.New("no such member")
	ErrForbidden   = errors.New("your role cannot make this change")
	ErrLastOwner   = errors.New("an org needs at least one owner")
)

// reservedSlugs would collide with top-level dashboard routes (/login, /settings, …).
var reservedSlugs = []string{
	"_next", "admin", "api", "app", "auth", "billing", "docs", "help", "invites", "login", "logout",
	"new", "orgs", "pricing", "settings", "signup", "static", "status", "support", "www",
}

// Service implements org and member operations.
type Service struct{ store *store.Store }

// New returns a Service.
func New(s *store.Store) *Service { return &Service{store: s} }

// Create makes an org with ownerID as its first owner. The slug's format is
// checked by the database (one home for the rule); reserved slugs here.
func (s *Service) Create(ctx context.Context, ownerID uuid.UUID, slug, name string) (store.Org, error) {
	slug, name = strings.TrimSpace(slug), strings.TrimSpace(name)
	if slices.Contains(reservedSlugs, slug) {
		return store.Org{}, ErrInvalidSlug
	}
	var o store.Org
	err := s.store.WithTx(ctx, func(q *store.Tx) error {
		var err error
		if o, err = q.CreateOrg(ctx, store.CreateOrgParams{Slug: slug, Name: name}); err != nil {
			return err
		}
		return q.PutMembership(ctx, store.PutMembershipParams{OrgID: o.ID, UserID: ownerID, Role: store.MemberRoleOwner})
	})
	switch {
	case store.IsUniqueViolation(err):
		return store.Org{}, ErrSlugTaken
	case store.IsCheckViolation(err):
		return store.Org{}, orgCheckError(err)
	case err != nil:
		return store.Org{}, fmt.Errorf("create org: %w", err)
	}
	return o, nil
}

// Rename changes the org's display name (needs rbac.ManageOrg, checked by the API guard).
func (s *Service) Rename(ctx context.Context, a rbac.Access, name string) (store.Org, error) {
	o, err := s.store.RenameOrg(ctx, store.RenameOrgParams{ID: a.Org.ID, Name: strings.TrimSpace(name)})
	if store.IsCheckViolation(err) {
		return store.Org{}, ErrInvalidName
	}
	if err != nil {
		return store.Org{}, fmt.Errorf("rename org: %w", err)
	}
	return o, nil
}

// ChangeRole sets target's role to role on behalf of the caller in a.
func (s *Service) ChangeRole(ctx context.Context, a rbac.Access, actorID, target uuid.UUID, role store.MemberRole) error {
	return s.changeMember(ctx, a.Org.ID, actorID, target, &role)
}

// Remove takes target out of the org on behalf of the caller in a.
func (s *Service) Remove(ctx context.Context, a rbac.Access, actorID, target uuid.UUID) error {
	return s.changeMember(ctx, a.Org.ID, actorID, target, nil)
}

// changeMember updates (role != nil) or removes (role == nil) a member. In one
// transaction it locks the actor, the target and every owner (LockMembers),
// re-reads the actor's role, and applies rbac.CanAssign and the last-owner rule.
func (s *Service) changeMember(ctx context.Context, orgID, actorID, target uuid.UUID, role *store.MemberRole) error {
	return s.store.WithTx(ctx, func(q *store.Tx) error {
		rows, err := q.LockMembers(ctx, store.LockMembersParams{OrgID: orgID, UserIds: []uuid.UUID{actorID, target}})
		if err != nil {
			return fmt.Errorf("lock members: %w", err)
		}
		roles, owners := map[uuid.UUID]store.MemberRole{}, 0
		for _, r := range rows {
			roles[r.UserID] = r.Role
			if r.Role == store.MemberRoleOwner {
				owners++
			}
		}
		actor, ok := roles[actorID]
		if !ok {
			return ErrForbidden // removed since the guard checked
		}
		from, ok := roles[target]
		if !ok {
			return ErrNotMember
		}
		to := from
		if role != nil {
			to = *role
		}
		if !rbac.CanAssign(actor, from, to) {
			return ErrForbidden
		}
		if from == store.MemberRoleOwner && (role == nil || to != store.MemberRoleOwner) && owners <= 1 {
			return ErrLastOwner
		}
		if role == nil {
			return q.DeleteMember(ctx, store.DeleteMemberParams{OrgID: orgID, UserID: target})
		}
		return q.SetMemberRole(ctx, store.SetMemberRoleParams{OrgID: orgID, UserID: target, Role: to})
	})
}

// orgCheckError names which orgs CHECK constraint a create failed.
func orgCheckError(err error) error {
	if strings.Contains(store.ViolatedConstraint(err), "slug") {
		return ErrInvalidSlug
	}
	return ErrInvalidName
}
