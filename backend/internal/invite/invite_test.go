package invite_test

import (
	"errors"
	"net/url"
	"testing"

	"github.com/google/uuid"

	"github.com/august-dev/august/backend/internal/invite"
	"github.com/august-dev/august/backend/internal/org"
	"github.com/august-dev/august/backend/internal/ratelimit"
	"github.com/august-dev/august/backend/internal/rbac"
	"github.com/august-dev/august/backend/internal/store"
	"github.com/august-dev/august/backend/internal/testutil"
)

const bob = "bob@example.com"

type env struct {
	svc   *invite.Service
	store *store.Store
	dbURL string
	mail  *testutil.Mailbox
	owner store.User
	org   store.Org
}

func newEnv(t *testing.T) env {
	t.Helper()
	e := env{dbURL: testutil.NewDatabase(t), mail: &testutil.Mailbox{}}
	e.store = testutil.OpenStore(t, e.dbURL)
	pub, _ := url.Parse("https://app.example.com")
	e.svc = invite.New(invite.Options{Store: e.store, Jobs: testutil.NewInserter(t, e.store), Mailer: e.mail, PublicURL: pub})
	e.owner = e.user(t, "owner@example.com")
	var err error
	if e.org, err = org.New(e.store).Create(t.Context(), e.owner.ID, "acme", "Acme"); err != nil {
		t.Fatal(err)
	}
	return e
}

func (e env) user(t *testing.T, email string) store.User {
	t.Helper()
	u, err := e.store.CreateUser(t.Context(), store.CreateUserParams{Email: email})
	if err != nil {
		t.Fatal(err)
	}
	return u
}

func (e env) as(role store.MemberRole) rbac.Access { return rbac.Access{Org: e.org, Role: role} }

// invite creates an invite as the owner, with role, and sends its email.
func (e env) invite(t *testing.T, email string, role store.MemberRole) (store.Invite, string) {
	t.Helper()
	inv, err := e.svc.Create(t.Context(), e.as(store.MemberRoleOwner), e.owner.ID, email, role)
	if err != nil {
		t.Fatal(err)
	}
	testutil.WorkJobs(t, e.store, &invite.EmailWorker{Service: e.svc})
	return inv, e.mail.MagicLinkToken(t, email)
}

func TestRevoke(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	inv, tok := e.invite(t, bob, store.MemberRoleOwner)
	if err := e.svc.Revoke(t.Context(), e.as(store.MemberRoleAdmin), inv.ID); !errors.Is(err, invite.ErrRole) {
		t.Errorf("admin revokes an owner invite: %v, want ErrRole", err)
	}
	if err := e.svc.Revoke(t.Context(), e.as(store.MemberRoleOwner), inv.ID); err != nil {
		t.Fatal(err)
	}
	if err := e.svc.Revoke(t.Context(), e.as(store.MemberRoleOwner), inv.ID); !errors.Is(err, invite.ErrNotFound) {
		t.Errorf("revoke twice: %v, want ErrNotFound", err)
	}
	if _, err := e.svc.Accept(t.Context(), e.user(t, bob), tok); !errors.Is(err, invite.ErrInvalid) {
		t.Errorf("accept a revoked invite: %v, want ErrInvalid", err)
	}
	if err := e.svc.Revoke(t.Context(), e.as(store.MemberRoleOwner), uuid.New()); !errors.Is(err, invite.ErrNotFound) {
		t.Errorf("revoke unknown: %v", err)
	}
}

func TestResendAndExpiry(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	_, first := e.invite(t, bob, store.MemberRoleMember)
	_, second := e.invite(t, bob, store.MemberRoleMember)
	u := e.user(t, bob)
	if _, err := e.svc.Accept(t.Context(), u, first); !errors.Is(err, invite.ErrInvalid) {
		t.Errorf("the replaced link: %v, want ErrInvalid", err)
	}
	testutil.ExecSQL(t, e.dbURL, "UPDATE invites SET expires_at = now() - interval '1 second'")
	if _, err := e.svc.Accept(t.Context(), u, second); !errors.Is(err, invite.ErrInvalid) {
		t.Errorf("an expired link: %v, want ErrInvalid", err)
	}
	// The email job of an expired invite sends nothing.
	sent := len(e.mail.Messages())
	if _, err := e.svc.Create(t.Context(), e.as(store.MemberRoleOwner), e.owner.ID, "carol@example.com", store.MemberRoleViewer); err != nil {
		t.Fatal(err)
	}
	testutil.ExecSQL(t, e.dbURL, "UPDATE invites SET expires_at = now() - interval '1 second'")
	testutil.WorkJobs(t, e.store, &invite.EmailWorker{Service: e.svc})
	if n := len(e.mail.Messages()); n != sent {
		t.Errorf("%d emails for an expired invite", n-sent)
	}
}

func TestDailyLimit(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	owner := e.as(store.MemberRoleOwner)
	for range 50 {
		if _, err := e.svc.Create(t.Context(), owner, e.owner.ID, bob, store.MemberRoleViewer); err != nil {
			t.Fatal(err)
		}
	}
	_, err := e.svc.Create(t.Context(), owner, e.owner.ID, bob, store.MemberRoleViewer)
	if !errors.Is(err, invite.ErrLimited) || ratelimit.RetryAfter(err) <= 0 {
		t.Errorf("51st invite today: %v, want ErrLimited with a retry time", err)
	}
	if open, _ := e.svc.List(t.Context(), e.org.ID); len(open) != 1 {
		t.Errorf("%d open invites for one address, want 1", len(open))
	}
}
