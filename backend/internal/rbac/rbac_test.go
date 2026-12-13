package rbac

import (
	"testing"

	"github.com/august-dev/august/backend/internal/store"
)

const (
	owner  = store.MemberRoleOwner
	admin  = store.MemberRoleAdmin
	member = store.MemberRoleMember
	viewer = store.MemberRoleViewer
)

// TestTable mirrors the table in .docs/04-frontend/auth-and-rbac.md row by row.
func TestTable(t *testing.T) {
	t.Parallel()
	want := map[Capability][]store.MemberRole{
		View:          {owner, admin, member, viewer},
		OperateRuns:   {owner, admin, member},
		Triage:        {owner, admin, member},
		ManageRepos:   {owner, admin},
		ManageMembers: {owner, admin},
		ManageTokens:  {owner, admin},
		ManageOrg:     {owner},
	}
	for _, c := range All() {
		for _, role := range store.AllMemberRoleValues() {
			allowed := false
			for _, r := range want[c] {
				allowed = allowed || r == role
			}
			if got := Can(role, c); got != allowed {
				t.Errorf("Can(%s, %s) = %v, want %v", role, c, got, allowed)
			}
		}
	}
	if Can("intruder", View) || len(Capabilities("intruder")) != 0 {
		t.Error("an unknown role was granted something")
	}
	caps := Capabilities(viewer)
	caps[0] = ManageOrg // the caller's copy must not change the table
	if Can(viewer, ManageOrg) {
		t.Error("Capabilities returned the table's own slice")
	}
}

func TestCanAssign(t *testing.T) {
	t.Parallel()
	tests := []struct {
		actor, from, to store.MemberRole
		want            bool
	}{
		{owner, member, owner, true},
		{owner, owner, admin, true},
		{admin, member, admin, true},
		{admin, viewer, member, true},
		{admin, member, owner, false}, // only owners create owners
		{admin, owner, admin, false},  // only owners demote owners
		{admin, owner, owner, false},  // ... or remove them
		{member, viewer, member, false},
		{viewer, viewer, viewer, false},
	}
	for _, tt := range tests {
		if got := CanAssign(tt.actor, tt.from, tt.to); got != tt.want {
			t.Errorf("CanAssign(%s, %s→%s) = %v, want %v", tt.actor, tt.from, tt.to, got, tt.want)
		}
	}
}
