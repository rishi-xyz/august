package org_test

import (
	"errors"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"

	"github.com/august-dev/august/backend/internal/org"
	"github.com/august-dev/august/backend/internal/rbac"
	"github.com/august-dev/august/backend/internal/store"
	"github.com/august-dev/august/backend/internal/testutil"
)

type env struct {
	svc   *org.Service
	store *store.Store
	org   store.Org
	users map[store.MemberRole]uuid.UUID // one member per role; owner created the org
}

// newEnv creates an org "acme" with one member of each role.
func newEnv(t *testing.T) env {
	t.Helper()
	s := testutil.NewStore(t)
	e := env{svc: org.New(s), store: s, users: map[store.MemberRole]uuid.UUID{}}
	for _, role := range store.AllMemberRoleValues() {
		u, err := s.CreateUser(t.Context(), store.CreateUserParams{Email: string(role) + "@example.com"})
		if err != nil {
			t.Fatal(err)
		}
		e.users[role] = u.ID
	}
	var err error
	if e.org, err = e.svc.Create(t.Context(), e.users[store.MemberRoleOwner], "acme", "Acme"); err != nil {
		t.Fatal(err)
	}
	for _, role := range []store.MemberRole{store.MemberRoleAdmin, store.MemberRoleMember, store.MemberRoleViewer} {
		if err := s.PutMembership(t.Context(), store.PutMembershipParams{OrgID: e.org.ID, UserID: e.users[role], Role: role}); err != nil {
			t.Fatal(err)
		}
	}
	return e
}

// as returns the Access of the member with role.
func (e env) as(role store.MemberRole) rbac.Access { return rbac.Access{Org: e.org, Role: role} }

func (e env) role(t *testing.T, user uuid.UUID) store.MemberRole {
	t.Helper()
	r, err := e.store.GetMembershipRole(t.Context(), store.GetMembershipRoleParams{OrgID: e.org.ID, UserID: user})
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestCreate(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	owner := e.users[store.MemberRoleOwner]
	if e.role(t, owner) != store.MemberRoleOwner || e.org.Plan != store.OrgPlanFree {
		t.Fatalf("creator role/plan wrong: %+v", e.org)
	}
	tests := []struct {
		slug, name string
		want       error
	}{
		{"acme", "Again", org.ErrSlugTaken},
		{"Acme-Caps", "X", org.ErrInvalidSlug},
		{"-dash", "X", org.ErrInvalidSlug},
		{strings.Repeat("a", 41), "X", org.ErrInvalidSlug},
		{"settings", "Reserved", org.ErrInvalidSlug},
		{"invites", "Reserved", org.ErrInvalidSlug},
		{"fine", "", org.ErrInvalidName},
		{"fine", strings.Repeat("n", 101), org.ErrInvalidName},
	}
	for _, tt := range tests {
		if _, err := e.svc.Create(t.Context(), owner, tt.slug, tt.name); !errors.Is(err, tt.want) {
			t.Errorf("Create(%q, %q) = %v, want %v", tt.slug, tt.name, err, tt.want)
		}
	}
	if _, err := e.svc.Create(t.Context(), owner, "  beta-2 ", " Beta "); err != nil {
		t.Errorf("a valid org with surrounding spaces: %v", err)
	}
}

func TestRename(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	o, err := e.svc.Rename(t.Context(), e.as(store.MemberRoleOwner), " Acme Inc ")
	if err != nil || o.Name != "Acme Inc" || o.Slug != "acme" {
		t.Fatalf("Rename = %+v, %v", o, err)
	}
	if _, err := e.svc.Rename(t.Context(), e.as(store.MemberRoleOwner), " "); !errors.Is(err, org.ErrInvalidName) {
		t.Errorf("empty name: %v", err)
	}
}

func TestChangeRole(t *testing.T) {
	t.Parallel()
	const (
		owner  = store.MemberRoleOwner
		admin  = store.MemberRoleAdmin
		member = store.MemberRoleMember
		viewer = store.MemberRoleViewer
	)
	tests := []struct {
		name          string
		actor, target store.MemberRole
		to            store.MemberRole
		want          error
	}{
		{"admin promotes viewer", admin, viewer, member, nil},
		{"owner makes admin an owner", owner, admin, owner, nil},
		{"admin cannot create an owner", admin, member, owner, org.ErrForbidden},
		{"admin cannot demote the owner", admin, owner, admin, org.ErrForbidden},
		{"member cannot manage", member, viewer, admin, org.ErrForbidden},
		{"sole owner cannot step down", owner, owner, admin, org.ErrLastOwner},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e := newEnv(t)
			target := e.users[tt.target]
			err := e.svc.ChangeRole(t.Context(), e.as(tt.actor), e.users[tt.actor], target, tt.to)
			if !errors.Is(err, tt.want) {
				t.Fatalf("ChangeRole = %v, want %v", err, tt.want)
			}
			want := tt.target
			if tt.want == nil {
				want = tt.to
			}
			if got := e.role(t, target); got != want {
				t.Errorf("role after = %s, want %s", got, want)
			}
		})
	}
}

func TestRemove(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	owner, admin, viewer := e.users[store.MemberRoleOwner], e.users[store.MemberRoleAdmin], e.users[store.MemberRoleViewer]

	if err := e.svc.Remove(t.Context(), e.as(store.MemberRoleAdmin), admin, owner); !errors.Is(err, org.ErrForbidden) {
		t.Errorf("admin removing the owner: %v", err)
	}
	if err := e.svc.Remove(t.Context(), e.as(store.MemberRoleOwner), owner, owner); !errors.Is(err, org.ErrLastOwner) {
		t.Errorf("sole owner removing themselves: %v", err)
	}
	if err := e.svc.Remove(t.Context(), e.as(store.MemberRoleAdmin), admin, viewer); err != nil {
		t.Fatal(err)
	}
	if err := e.svc.Remove(t.Context(), e.as(store.MemberRoleAdmin), admin, viewer); !errors.Is(err, org.ErrNotMember) {
		t.Errorf("removing twice: %v", err)
	}
}

// TestOwnersCannotDemoteEachOtherAway races two owners demoting each other;
// the row locks must let exactly one through, so the org keeps an owner.
func TestOwnersCannotDemoteEachOtherAway(t *testing.T) {
	t.Parallel()
	for range 5 {
		e := newEnv(t)
		a, b := e.users[store.MemberRoleOwner], e.users[store.MemberRoleAdmin]
		if err := e.svc.ChangeRole(t.Context(), e.as(store.MemberRoleOwner), a, b, store.MemberRoleOwner); err != nil {
			t.Fatal(err)
		}
		errs := make([]error, 2)
		var wg sync.WaitGroup
		for i, pair := range [][2]uuid.UUID{{a, b}, {b, a}} {
			wg.Go(func() {
				errs[i] = e.svc.ChangeRole(t.Context(), e.as(store.MemberRoleOwner), pair[0], pair[1], store.MemberRoleAdmin)
			})
		}
		wg.Wait()
		failed := 0
		for _, err := range errs {
			if err != nil {
				failed++
				if !errors.Is(err, org.ErrLastOwner) && !errors.Is(err, org.ErrForbidden) {
					t.Fatalf("unexpected error: %v", err)
				}
			}
		}
		if failed != 1 {
			t.Fatalf("%d of 2 concurrent demotions failed, want exactly 1 (errors %v)", failed, errs)
		}
	}
}
