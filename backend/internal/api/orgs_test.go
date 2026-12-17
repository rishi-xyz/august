package api

import (
	"encoding/json"
	"net/http"
	"slices"
	"testing"

	"github.com/google/uuid"

	"github.com/august-dev/august/backend/internal/store"
)

// user is a signed-in test user.
type user struct {
	session, csrf string
	id            string
}

func (a testAPI) newUser(t *testing.T, addr string) user {
	t.Helper()
	s, c := a.signIn(t, addr)
	return user{session: s, csrf: c, id: a.me(t, s).User.Id.String()}
}

// as sends r as u (session + CSRF).
func (a testAPI) as(t *testing.T, u user, r req) int {
	t.Helper()
	r.session, r.csrf = u.session, u.csrf
	return a.do(t, r).Code
}

// join adds u to the org with role, as an invite would (invites: checklist 2.10).
func (a testAPI) join(t *testing.T, orgID string, u user, role store.MemberRole) {
	t.Helper()
	p := store.PutMembershipParams{OrgID: uuid.MustParse(orgID), UserID: uuid.MustParse(u.id), Role: role}
	if err := a.db.PutMembership(t.Context(), p); err != nil {
		t.Fatal(err)
	}
}

// createOrg creates the org "acme" owned by u and returns it.
func (a testAPI) createOrg(t *testing.T, u user) Org {
	t.Helper()
	rec := a.do(t, req{method: "POST", path: "/v1/orgs", body: `{"slug":"acme","name":"Acme"}`, session: u.session, csrf: u.csrf})
	var o Org
	if rec.Code != http.StatusCreated || json.Unmarshal(rec.Body.Bytes(), &o) != nil {
		t.Fatalf("create org: %d %s", rec.Code, rec.Body)
	}
	return o
}

func TestCreateOrgAndMe(t *testing.T) {
	t.Parallel()
	a := newTestAPI(t, nil)
	owner := a.newUser(t, "owner@example.com")

	rec := a.do(t, req{method: "POST", path: "/v1/orgs", body: `{"slug":"acme","name":"Acme"}`, session: owner.session, csrf: owner.csrf})
	var o Org
	if rec.Code != http.StatusCreated || json.Unmarshal(rec.Body.Bytes(), &o) != nil {
		t.Fatalf("create: %d %s", rec.Code, rec.Body)
	}
	if o.Role != MemberRoleOwner || o.Plan != OrgPlanFree || !slices.Contains(o.Capabilities, CapabilityManageOrg) {
		t.Errorf("org = %+v", o)
	}
	if me := a.me(t, owner.session); len(me.Orgs) != 1 || me.Orgs[0].Slug != "acme" || len(me.Orgs[0].Capabilities) != 7 {
		t.Errorf("me.orgs = %+v", me.Orgs)
	}
	wantProblem(t, a.do(t, req{method: "POST", path: "/v1/orgs", body: `{"slug":"acme","name":"Again"}`, session: owner.session, csrf: owner.csrf}), http.StatusConflict)
	wantProblem(t, a.do(t, req{method: "POST", path: "/v1/orgs", body: `{"slug":"login","name":"X"}`, session: owner.session, csrf: owner.csrf}), http.StatusBadRequest)
	wantProblem(t, a.do(t, req{method: "POST", path: "/v1/orgs", body: `{"slug":"x","name":"X"}`}), http.StatusUnauthorized)
}

// TestOrgPermissions walks the role table over HTTP: every role against
// every org-scoped operation.
func TestOrgPermissions(t *testing.T) {
	t.Parallel()
	a := newTestAPI(t, nil)
	users := map[store.MemberRole]user{}
	for _, role := range store.AllMemberRoleValues() {
		users[role] = a.newUser(t, string(role)+"@example.com")
	}
	outsider := a.newUser(t, "outsider@example.com")
	o := a.createOrg(t, users[store.MemberRoleOwner])
	for _, role := range []store.MemberRole{store.MemberRoleAdmin, store.MemberRoleMember, store.MemberRoleViewer} {
		a.join(t, o.Id.String(), users[role], role)
	}
	target := users[store.MemberRoleViewer].id

	ops := []struct {
		name    string
		r       req
		allowed []store.MemberRole
		okCode  int
	}{
		{"get org", req{method: "GET", path: "/v1/orgs/acme"}, store.AllMemberRoleValues(), 200},
		{"list members", req{method: "GET", path: "/v1/orgs/acme/members"}, store.AllMemberRoleValues(), 200},
		{"rename", req{method: "PATCH", path: "/v1/orgs/acme", body: `{"name":"Acme Inc"}`}, []store.MemberRole{"owner"}, 200},
		{"change role", req{method: "PATCH", path: "/v1/orgs/acme/members/" + target, body: `{"role":"viewer"}`}, []store.MemberRole{"owner", "admin"}, 204},
	}
	for _, op := range ops {
		for _, role := range store.AllMemberRoleValues() {
			want := http.StatusForbidden
			if slices.Contains(op.allowed, role) {
				want = op.okCode
			}
			if got := a.as(t, users[role], op.r); got != want {
				t.Errorf("%s as %s: %d, want %d", op.name, role, got, want)
			}
		}
		if got := a.as(t, outsider, op.r); got != http.StatusNotFound {
			t.Errorf("%s as outsider: %d, want 404 (orgs are not revealed)", op.name, got)
		}
	}
	if got := a.as(t, users[store.MemberRoleOwner], req{method: "GET", path: "/v1/orgs/nope"}); got != http.StatusNotFound {
		t.Errorf("unknown org: %d", got)
	}
}

func TestMemberRules(t *testing.T) {
	t.Parallel()
	a := newTestAPI(t, nil)
	owner, admin, viewer := a.newUser(t, "o@example.com"), a.newUser(t, "a@example.com"), a.newUser(t, "v@example.com")
	o := a.createOrg(t, owner)
	a.join(t, o.Id.String(), admin, store.MemberRoleAdmin)
	a.join(t, o.Id.String(), viewer, store.MemberRoleViewer)
	member := func(id string) string { return "/v1/orgs/acme/members/" + id }

	tests := []struct {
		name string
		as   user
		r    req
		want int
	}{
		{"admin cannot create an owner", admin, req{method: "PATCH", path: member(viewer.id), body: `{"role":"owner"}`}, 403},
		{"admin cannot remove the owner", admin, req{method: "DELETE", path: member(owner.id)}, 403},
		{"unknown role", owner, req{method: "PATCH", path: member(viewer.id), body: `{"role":"god"}`}, 400},
		{"not a member", owner, req{method: "DELETE", path: member("0190a6a0-0000-7000-8000-000000000000")}, 404},
		{"sole owner cannot leave", owner, req{method: "DELETE", path: member(owner.id)}, 409},
		{"admin removes viewer", admin, req{method: "DELETE", path: member(viewer.id)}, 204},
		{"removed viewer loses access", viewer, req{method: "GET", path: "/v1/orgs/acme"}, 404},
	}
	for _, tt := range tests {
		if got := a.as(t, tt.as, tt.r); got != tt.want {
			t.Errorf("%s: %d, want %d", tt.name, got, tt.want)
		}
	}

	var members []Member
	rec := a.do(t, req{method: "GET", path: "/v1/orgs/acme/members", session: owner.session})
	if json.Unmarshal(rec.Body.Bytes(), &members) != nil || len(members) != 2 || members[0].Role != MemberRoleOwner {
		t.Errorf("members = %+v", members)
	}
}

func TestOpCapability(t *testing.T) {
	t.Parallel()
	tests := []struct {
		path    string
		ext     any
		wantErr bool
	}{
		{"/v1/orgs/{org}", "view", false},
		{"/v1/me", nil, false},
		{"/v1/orgs/{org}/members", nil, true},      // forgot the capability
		{"/v1/orgs/{org}", "superpower", true},     // unknown
		{"/v1/me", "view", true},                   // capability outside an org
		{"/v1/orgs/{org}", map[string]any{}, true}, // not a string
	}
	for _, tt := range tests {
		if _, err := opCapability(tt.path, tt.ext); (err != nil) != tt.wantErr {
			t.Errorf("opCapability(%s, %v) err = %v, wantErr %v", tt.path, tt.ext, err, tt.wantErr)
		}
	}
}
