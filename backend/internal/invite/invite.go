// Package invite brings people into an org: an admin invites an email
// address with a role, August emails a one-time link, and the person accepts
// it signed in with that address (.docs/04-frontend/auth-and-rbac.md#invites).
package invite

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/riverqueue/river"

	"github.com/august-dev/august/backend/internal/auth"
	"github.com/august-dev/august/backend/internal/jobs"
	"github.com/august-dev/august/backend/internal/mail"
	"github.com/august-dev/august/backend/internal/ratelimit"
	"github.com/august-dev/august/backend/internal/rbac"
	"github.com/august-dev/august/backend/internal/store"
	"github.com/august-dev/august/backend/internal/token"
)

// Limits.
const (
	TTL         = 7 * 24 * time.Hour
	orgDailyMax = 50 // invites an org may send per day, to protect the mail server's reputation
)

// Errors returned to the API layer.
var (
	ErrRole          = errors.New("your role cannot invite with this role")
	ErrAlreadyMember = errors.New("this address already belongs to a member")
	ErrNotFound      = errors.New("no such invite")
	// ErrInvalid covers an unknown, used, revoked or expired token: one answer for all.
	ErrInvalid = errors.New("this invite link is invalid, used, revoked or expired")
	// ErrWrongUser means the signed-in user's email is not the invited one.
	ErrWrongUser = errors.New("this invite is for another email address; sign in with that address")
	ErrLimited   = errors.New("too many invites sent today")
)

// Options configures New.
type Options struct {
	Store *store.Store
	// Jobs enqueues invite emails (API process).
	Jobs jobs.Enqueuer
	// Mailer sends them (worker process, EmailWorker).
	Mailer auth.Mailer
	// PublicURL is the dashboard origin the link points at.
	PublicURL *url.URL
	Log       *slog.Logger
}

// Service implements invites.
type Service struct {
	store     *store.Store
	jobs      jobs.Enqueuer
	mailer    auth.Mailer
	publicURL *url.URL
	perOrg    *ratelimit.Limiter
	log       *slog.Logger
}

// New returns a Service.
func New(o Options) *Service {
	return &Service{
		store: o.Store, jobs: o.Jobs, mailer: o.Mailer, publicURL: o.PublicURL, log: o.Log,
		perOrg: ratelimit.New(o.Store, "invite-org", orgDailyMax, 24*time.Hour),
	}
}

// Create invites email to a's org with role, replacing the address's open
// invite, and queues the email. The inviter may only grant roles they could
// assign (rbac.CanAssign). Over the daily limit the error wraps ErrLimited
// and a *ratelimit.LimitError.
func (s *Service) Create(ctx context.Context, a rbac.Access, inviter uuid.UUID, email string, role store.MemberRole) (store.Invite, error) {
	email, err := auth.NormalizeEmail(email)
	if err != nil {
		return store.Invite{}, err
	}
	if !rbac.CanAssign(a.Role, role, role) {
		return store.Invite{}, ErrRole
	}
	if err := s.perOrg.Allow(ctx, a.Org.ID.String()); err != nil {
		if errors.Is(err, ratelimit.ErrLimited) {
			return store.Invite{}, fmt.Errorf("%w: %w", ErrLimited, err)
		}
		return store.Invite{}, err
	}
	var inv store.Invite
	err = s.store.WithTx(ctx, func(tx *store.Tx) error {
		member, err := tx.IsMemberByEmail(ctx, store.IsMemberByEmailParams{OrgID: a.Org.ID, Email: email})
		if err != nil {
			return fmt.Errorf("check membership: %w", err)
		}
		if member {
			return ErrAlreadyMember
		}
		if err := tx.RevokeOpenInvite(ctx, store.RevokeOpenInviteParams{OrgID: a.Org.ID, Email: email}); err != nil {
			return fmt.Errorf("replace open invite: %w", err)
		}
		inv, err = tx.CreateInvite(ctx, store.CreateInviteParams{
			OrgID: a.Org.ID, Email: email, Role: role, InvitedBy: &inviter, TtlSeconds: TTL.Seconds(),
		})
		if err != nil {
			return fmt.Errorf("create invite: %w", err)
		}
		return s.jobs.Enqueue(ctx, tx, jobs.SendInvite{OrgID: inv.OrgID, InviteID: inv.ID})
	})
	return inv, err
}

// List returns the org's open invites, newest first.
func (s *Service) List(ctx context.Context, orgID uuid.UUID) ([]store.Invite, error) {
	return s.store.ListOpenInvites(ctx, orgID)
}

// Revoke closes an open invite. Only an owner may revoke an owner invite.
func (s *Service) Revoke(ctx context.Context, a rbac.Access, id uuid.UUID) error {
	return s.store.WithTx(ctx, func(tx *store.Tx) error {
		inv, err := tx.GetOpenInvite(ctx, store.GetOpenInviteParams{OrgID: a.Org.ID, ID: id})
		if errors.Is(err, store.ErrNotFound) {
			return ErrNotFound
		}
		if err != nil {
			return fmt.Errorf("load invite: %w", err)
		}
		if !rbac.CanAssign(a.Role, inv.Role, inv.Role) {
			return ErrRole
		}
		return tx.RevokeInvite(ctx, store.RevokeInviteParams{OrgID: a.Org.ID, ID: id})
	})
}

// Accept adds user to the invite's org with its role, and returns the org and
// the user's role in it. The user must be signed in with the invited
// address, so a forwarded link is useless. A user who is already a member
// keeps their role.
func (s *Service) Accept(ctx context.Context, user store.User, raw string) (rbac.Access, error) {
	var a rbac.Access
	err := s.store.WithTx(ctx, func(tx *store.Tx) error {
		inv, err := tx.LockInviteByToken(ctx, token.Hash(raw))
		if errors.Is(err, store.ErrNotFound) {
			return ErrInvalid
		}
		if err != nil {
			return fmt.Errorf("load invite: %w", err)
		}
		if !strings.EqualFold(inv.Email, user.Email) {
			return ErrWrongUser
		}
		if err := tx.JoinOrg(ctx, store.JoinOrgParams{OrgID: inv.OrgID, UserID: user.ID, Role: inv.Role}); err != nil {
			return fmt.Errorf("join org: %w", err)
		}
		if err := tx.AcceptInvite(ctx, store.AcceptInviteParams{UserID: &user.ID, OrgID: inv.OrgID, ID: inv.ID}); err != nil {
			return fmt.Errorf("accept invite: %w", err)
		}
		if a.Org, err = tx.GetOrg(ctx, inv.OrgID); err != nil {
			return fmt.Errorf("load org: %w", err)
		}
		a.Role, err = tx.GetMembershipRole(ctx, store.GetMembershipRoleParams{OrgID: inv.OrgID, UserID: user.ID})
		return err
	})
	return a, err
}

// inviteText is the invite email; the arguments are inviter, org, role and link.
const inviteText = `%s invited you to join %q on August as %s.

Open this link to accept. It works once and expires in 7 days. Sign in with
this email address when asked:

%s

If you did not expect this, you can ignore this email.
`

// SendEmail creates the invite's token and emails its link. An invite that
// was accepted, revoked or has expired meanwhile gets no email. A retry makes
// a fresh token, so only the newest link works.
func (s *Service) SendEmail(ctx context.Context, orgID, id uuid.UUID) error {
	if s.mailer == nil {
		return errors.New("invite: no mailer configured")
	}
	return s.store.WithTx(ctx, func(tx *store.Tx) error {
		row, err := tx.LockInviteForEmail(ctx, store.LockInviteForEmailParams{OrgID: orgID, ID: id})
		if errors.Is(err, store.ErrNotFound) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("load invite: %w", err)
		}
		raw, hash := token.New()
		if err := tx.SetInviteToken(ctx, store.SetInviteTokenParams{TokenHash: hash, OrgID: orgID, ID: id}); err != nil {
			return fmt.Errorf("set invite token: %w", err)
		}
		inviter := row.InviterName
		if inviter == "" {
			inviter = "A teammate"
		}
		// The token travels in the URL fragment, out of server logs (as sign-in links do).
		link := s.publicURL.JoinPath("/invites/accept").String() + "#token=" + raw
		return s.mailer.Send(ctx, mail.Message{
			To:      row.Invite.Email,
			Subject: fmt.Sprintf("Join %s on August", row.OrgName),
			Text:    fmt.Sprintf(inviteText, inviter, row.OrgName, row.Invite.Role, link),
		})
	})
}

// EmailWorker works jobs.SendInvite.
type EmailWorker struct {
	river.WorkerDefaults[jobs.SendInvite]
	Service *Service
}

// Work sends one invite email.
func (w *EmailWorker) Work(ctx context.Context, job *river.Job[jobs.SendInvite]) error {
	return w.Service.SendEmail(ctx, job.Args.OrgID, job.Args.InviteID)
}
