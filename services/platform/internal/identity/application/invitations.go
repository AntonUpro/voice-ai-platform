package application

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"strings"
	"time"

	"github.com/AntonUpro/voice-ai-platform/internal/organization"
	"github.com/AntonUpro/voice-ai-platform/services/platform/internal/identity/domain"
	mail "github.com/AntonUpro/voice-ai-platform/services/platform/internal/mail/application"
	message "github.com/AntonUpro/voice-ai-platform/services/platform/internal/mail/domain"
)

type Invitation struct {
	ID, OrganizationID, OrganizationName, Email string
	Role                                        domain.Role
	Expires                                     time.Time
}

type InvitationAccess interface {
	Incoming(context.Context) ([]Invitation, error)
	Outgoing(context.Context, string) ([]Invitation, error)
	Pending(context.Context, string, string) (Invitation, error)
	CloseInvitation(context.Context, string, string) error
	DeliveryCount(context.Context, string, time.Time) (int, error)
	IssueInvitation(context.Context, Invitation, [32]byte, func(mail.Writer) error) (string, error)
	// Lock the active organization and resolve only the verified recipient's invitation.
	RecipientInvitation(context.Context, string, string, []byte) (Invitation, domain.Role, error)
	Join(context.Context, Invitation) error
}

func (s *Staff) ListIncomingInvitations(ctx context.Context, session string) ([]Invitation, error) {
	var result []Invitation
	err := s.Sessions.WithSession(ctx, session, func(a SessionAccess) error {
		var err error
		result, err = a.Incoming(ctx)
		return err
	})
	return result, err
}

func (s *Staff) ListInvitations(ctx context.Context, session, id string) ([]Invitation, error) {
	var result []Invitation
	err := s.Sessions.WithSession(ctx, session, func(a SessionAccess) error {
		if !organization.ValidID(id) {
			return ErrOrganizationNotFound
		}
		o, err := a.Organization(ctx, id, false)
		if err != nil {
			return err
		}
		if !o.Role.Allows(domain.ManageStaff) {
			return ErrForbidden
		}
		result, err = a.Outgoing(ctx, id)
		return err
	})
	return result, err
}

func (s *Staff) CreateInvitation(ctx context.Context, session, id, email string, role domain.Role) (Invitation, error) {
	i := Invitation{OrganizationID: id, Email: strings.ToLower(strings.TrimSpace(email)), Role: role}
	return s.send(ctx, session, i, false)
}

func (s *Staff) ResendInvitation(ctx context.Context, session, id, key string) (Invitation, error) {
	return s.send(ctx, session, Invitation{OrganizationID: id, ID: key}, true)
}

func (s *Staff) send(ctx context.Context, session string, i Invitation, resend bool) (Invitation, error) {
	id := i.OrganizationID
	event := change{"create_invitation", "organization", id}
	if resend {
		event = change{"resend_invitation", "invitation", i.ID}
	}
	err := s.change(ctx, session, id, event, func(a SessionAccess, o Organization, e *change) error {
		if resend && !organization.ValidID(i.ID) {
			return ErrStaffNotFound
		}
		if !o.Role.Allows(domain.ManageStaff) {
			return ErrForbidden
		}
		if resend {
			old, err := a.Pending(ctx, id, i.ID)
			if err != nil {
				return err
			}
			i = old
		}
		if !o.Role.CanManage(i.Role) {
			return ErrForbidden
		}
		if !message.ValidAddress(i.Email) {
			return ErrInvalidInvitation
		}
		now := s.Sessions.Now()
		count, err := a.DeliveryCount(ctx, id, now.Add(-24*time.Hour))
		if err != nil {
			return err
		}
		if count >= s.DailyLimit {
			return ErrRateLimited
		}
		if resend {
			if err := a.CloseInvitation(ctx, id, i.ID); err != nil {
				return err
			}
			if err := a.RecordAccess(ctx, id, "replace_invitation", "invitation", i.ID, true); err != nil {
				return err
			}
		}
		i.OrganizationName = o.Name
		i.Expires = now.Add(7 * 24 * time.Hour)
		token := rand.Text()
		i.ID, err = a.IssueInvitation(ctx, i, sha256.Sum256([]byte(token)), func(write mail.Writer) error {
			return s.Queue.Enqueue(ctx, write, message.Invitation, message.Message{
				To: i.Email, Subject: "Приглашение в организацию",
				Body: "Войдите или зарегистрируйтесь с этим email и примите приглашение в течение 7 дней.\n" + s.Origin + "/invitations/accept#organization_id=" + id + "&token=" + token,
			})
		})
		if err != nil {
			return err
		}
		e.kind, e.object = "invitation", i.ID
		return nil
	})
	if err != nil {
		return Invitation{}, err
	}
	return i, nil
}

func (s *Staff) RevokeInvitation(ctx context.Context, session, id, key string) error {
	return s.change(ctx, session, id, change{"revoke_invitation", "invitation", key}, func(a SessionAccess, o Organization, _ *change) error {
		if !organization.ValidID(key) {
			return ErrStaffNotFound
		}
		if !o.Role.Allows(domain.ManageStaff) {
			return ErrForbidden
		}
		i, err := a.Pending(ctx, id, key)
		if err != nil {
			return err
		}
		if !o.Role.CanManage(i.Role) {
			return ErrForbidden
		}
		return a.CloseInvitation(ctx, id, key)
	})
}

func (s *Staff) AcceptInvitation(ctx context.Context, session, id, key, token string) error {
	return s.Sessions.WithSession(ctx, session, func(a SessionAccess) error {
		if !organization.ValidID(id) {
			return ErrOrganizationNotFound
		}
		if (key == "") == (token == "") || key != "" && !organization.ValidID(key) {
			return ErrInvalidInvitation
		}
		var digest []byte
		if token != "" {
			sum := sha256.Sum256([]byte(token))
			digest = sum[:]
		}
		i, sender, err := a.RecipientInvitation(ctx, id, key, digest)
		if err != nil {
			return err
		}
		if !sender.CanManage(i.Role) || !s.Sessions.Now().Before(i.Expires) {
			return ErrStaffNotFound
		}
		if err := a.Join(ctx, i); err != nil {
			return err
		}
		if err := a.RecordAccess(ctx, id, "accept_invitation", "invitation", i.ID, true); err != nil {
			return err
		}
		return a.RecordAccess(ctx, id, "join_organization", "membership", a.UserID(), true)
	})
}
