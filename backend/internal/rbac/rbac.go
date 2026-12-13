// Package rbac is the single source of truth for what each org role may do
// (.docs/04-frontend/auth-and-rbac.md). The API enforces it per operation; the
// dashboard only reads the resulting capabilities to show or hide UI.
package rbac

import (
	"context"
	"slices"

	"github.com/august-dev/august/backend/internal/store"
)

// Capability is one thing a role may do in an org. The values match the
// Capability enum in api/openapi.yaml (enforced by a test).
type Capability string

// Capabilities, from least to most privileged.
const (
	// View runs, findings, flows, trends, artifacts and members.
	View Capability = "view"
	// Trigger, cancel or re-run runs.
	OperateRuns Capability = "operate_runs"
	// Triage findings (acknowledge, not a bug) and approve flows.
	Triage Capability = "triage"
	// Enable repos, edit config, manage secrets.
	ManageRepos Capability = "manage_repos"
	// Invite and remove members and change their roles (owners: see CanAssign).
	ManageMembers Capability = "manage_members"
	// Create and revoke runner API tokens.
	ManageTokens Capability = "manage_tokens"
	// Billing, plan, rename or delete the org, transfer ownership.
	ManageOrg Capability = "manage_org"
)

// All lists every capability in declaration order.
func All() []Capability {
	return []Capability{View, OperateRuns, Triage, ManageRepos, ManageMembers, ManageTokens, ManageOrg}
}

// grants is the permission table.
var grants = map[store.MemberRole][]Capability{
	store.MemberRoleViewer: {View},
	store.MemberRoleMember: {View, OperateRuns, Triage},
	store.MemberRoleAdmin:  {View, OperateRuns, Triage, ManageRepos, ManageMembers, ManageTokens},
	store.MemberRoleOwner:  All(),
}

// Can reports whether role grants c. Unknown roles grant nothing.
func Can(role store.MemberRole, c Capability) bool {
	return slices.Contains(grants[role], c)
}

// Capabilities returns what role may do, in declaration order.
func Capabilities(role store.MemberRole) []Capability {
	return slices.Clone(grants[role])
}

// CanAssign reports whether actor may change a member from role `from` to
// role `to` (use the same value for both when removing). Only an owner may
// touch an owner or create one; admins manage everyone else.
func CanAssign(actor, from, to store.MemberRole) bool {
	if !Can(actor, ManageMembers) {
		return false
	}
	if from == store.MemberRoleOwner || to == store.MemberRoleOwner {
		return actor == store.MemberRoleOwner
	}
	return true
}

// Access is the caller's membership in the org named by the request path.
type Access struct {
	Org  store.Org
	Role store.MemberRole
}

// accessKey is the context key for Access.
type accessKey struct{}

// WithAccess returns ctx carrying a.
func WithAccess(ctx context.Context, a Access) context.Context {
	return context.WithValue(ctx, accessKey{}, a)
}

// AccessFrom returns the Access set by WithAccess.
func AccessFrom(ctx context.Context) (Access, bool) {
	a, ok := ctx.Value(accessKey{}).(Access)
	return a, ok
}
