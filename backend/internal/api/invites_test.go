package api

import (
	"encoding/json"
	"net/http"
	"net/url"
	"testing"

	"github.com/august-dev/august/backend/internal/invite"
	"github.com/august-dev/august/backend/internal/store"
	"github.com/august-dev/august/backend/internal/testutil"
)

func TestInvites(t *testing.T) {
	t.Parallel()
	a := newTestAPI(t, nil)
	owner, admin := a.newUser(t, "owner@example.com"), a.newUser(t, "admin@example.com")
	bob, eve := a.newUser(t, "bob@example.com"), a.newUser(t, "eve@example.com")
	o := a.createOrg(t, owner)
	a.join(t, o.Id.String(), admin, store.MemberRoleAdmin)
	pub, _ := url.Parse(origin)
	mailer := &invite.EmailWorker{Service: invite.New(invite.Options{Store: a.db, Mailer: a.mail, PublicURL: pub})}
	inv := func(body string) req { return req{method: "POST", path: "/v1/orgs/acme/invites", body: body} }

	steps := []struct {
		name string
		as   user
		r    req
		want int
	}{
		{"admin cannot invite an owner", admin, inv(`{"email":"bob@example.com","role":"owner"}`), 403},
		{"already a member (any case)", owner, inv(`{"email":"ADMIN@example.com","role":"member"}`), 409},
		{"bad address", owner, inv(`{"email":"nope","role":"member"}`), 400},
		{"outsider", eve, inv(`{"email":"x@example.com","role":"member"}`), 404},
		{"invite", admin, inv(`{"email":"bob@example.com","role":"member"}`), 201},
		{"resend replaces it", admin, inv(`{"email":"bob@example.com","role":"viewer"}`), 201},
	}
	for _, s := range steps {
		if got := a.as(t, s.as, s.r); got != s.want {
			t.Errorf("%s: %d, want %d", s.name, got, s.want)
		}
	}
	if n := testutil.WorkJobs(t, a.db, mailer); n != 2 {
		t.Fatalf("%d invite email jobs, want 2", n)
	}
	accept := req{method: "POST", path: "/v1/invites/accept", body: `{"token":"` + a.mail.MagicLinkToken(t, "bob@example.com") + `"}`}
	if got := a.as(t, eve, accept); got != http.StatusForbidden {
		t.Errorf("accept as another user: %d, want 403", got)
	}
	rec := a.do(t, req{method: accept.method, path: accept.path, body: accept.body, session: bob.session, csrf: bob.csrf})
	var joined Org
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &joined) != nil || joined.Slug != "acme" || joined.Role != MemberRoleViewer {
		t.Fatalf("accept: %d %s (want the resent invite's role, viewer)", rec.Code, rec.Body)
	}
	if got := a.as(t, bob, accept); got != http.StatusNotFound {
		t.Errorf("second accept: %d, want 404 (single use)", got)
	}
	var open []Invite
	rec = a.do(t, req{method: "GET", path: "/v1/orgs/acme/invites", session: owner.session})
	if json.Unmarshal(rec.Body.Bytes(), &open) != nil || len(open) != 0 {
		t.Errorf("open invites after accept = %s", rec.Body)
	}
}
