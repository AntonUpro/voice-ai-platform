package application

import (
	"context"
	"errors"
	"time"

	"github.com/AntonUpro/voice-ai-platform/internal/organization"
	"github.com/AntonUpro/voice-ai-platform/services/platform/internal/identity/domain"
	mail "github.com/AntonUpro/voice-ai-platform/services/platform/internal/mail/application"
	message "github.com/AntonUpro/voice-ai-platform/services/platform/internal/mail/domain"
)

var ErrTransferNotFound = errors.New("ownership transfer not found")

const DeletionPeriod = 30 * 24 * time.Hour

type Transfer struct {
	ID, SenderID, RecipientID string
	Expires                   time.Time
}

type OwnershipAccess interface {
	PasswordHash(context.Context) (string, error)
	TransferRecipient(context.Context, string, string) (Member, error)
	CurrentTransfer(context.Context, string) (Transfer, error)
	ReplaceTransfer(context.Context, string, Transfer, func(mail.Writer, string) error) (string, error)
	CloseTransfer(context.Context, string, string) error
	RequestDeletion(context.Context, string, time.Time) error
	PendingDeletion(context.Context, string) (domain.Role, time.Time, error)
	Restore(context.Context, string, time.Time) error
}

func confirmPassword(ctx context.Context, a OwnershipAccess, password string) error {
	hash, err := a.PasswordHash(ctx)
	if err != nil {
		return err
	}
	if !domain.MatchesPassword(password, hash) {
		return ErrCurrentPassword
	}
	return nil
}

func (s *Staff) ProposeOwnershipTransfer(ctx context.Context, session, id, recipient, password string) (Transfer, error) {
	var t Transfer
	err := withHashSlot(ctx, func() error {
		return s.change(ctx, session, id, change{action: "propose_transfer", kind: "organization"}, func(a SessionAccess, o Organization, e *change) error {
			if !o.Role.Allows(domain.TransferOwnership) {
				return ErrForbidden
			}
			if !organization.ValidID(recipient) {
				return ErrStaffNotFound
			}
			if err := confirmPassword(ctx, a, password); err != nil {
				return err
			}
			target, err := a.TransferRecipient(ctx, id, recipient)
			if err != nil {
				return err
			}
			if target.Role != domain.Admin {
				return ErrForbidden
			}
			t = Transfer{SenderID: a.UserID(), RecipientID: recipient, Expires: s.Sessions.Now().Add(24 * time.Hour)}
			t.ID, err = a.ReplaceTransfer(ctx, id, t, func(write mail.Writer, key string) error {
				return s.Queue.Enqueue(ctx, write, message.OwnershipTransfer, message.Message{
					To: target.Email, Subject: "Передача владения организацией",
					Body: "Вам предложено стать владельцем организации «" + o.Name + "». Войдите в кабинет и ответьте в течение 24 часов.\n" + s.Origin + "/app/organizations/" + id + "/ownership-transfers/" + key,
				})
			})
			if err != nil {
				return err
			}
			e.kind, e.object = "ownership_transfer", t.ID
			return nil
		})
	})
	if err != nil {
		return Transfer{}, err
	}
	return t, nil
}

func (s *Staff) GetOwnershipTransfer(ctx context.Context, session, id string) (Transfer, error) {
	var result Transfer
	err := s.Sessions.WithSession(ctx, session, func(a SessionAccess) error {
		if !organization.ValidID(id) {
			return ErrOrganizationNotFound
		}
		o, err := a.Organization(ctx, id, false)
		if err != nil {
			return err
		}
		if o.Role != domain.Owner && o.Role != domain.Admin {
			return ErrForbidden
		}
		t, err := a.CurrentTransfer(ctx, id)
		if err != nil {
			return err
		}
		if (t.SenderID == a.UserID() || t.RecipientID == a.UserID()) && s.Sessions.Now().Before(t.Expires) {
			result = t
		}
		return nil
	})
	return result, err
}

func (s *Staff) AcceptOwnershipTransfer(ctx context.Context, session, id, key string) error {
	return s.resolveTransfer(ctx, session, id, key, "accept_transfer")
}

func (s *Staff) DeclineOwnershipTransfer(ctx context.Context, session, id, key string) error {
	return s.resolveTransfer(ctx, session, id, key, "decline_transfer")
}

func (s *Staff) RevokeOwnershipTransfer(ctx context.Context, session, id, key string) error {
	return s.resolveTransfer(ctx, session, id, key, "revoke_transfer")
}

func (s *Staff) resolveTransfer(ctx context.Context, session, id, key, action string) error {
	return s.change(ctx, session, id, change{action, "ownership_transfer", key}, func(a SessionAccess, o Organization, _ *change) error {
		if !organization.ValidID(key) {
			return ErrTransferNotFound
		}
		t, err := a.CurrentTransfer(ctx, id)
		if err != nil {
			return err
		}
		if t.ID != key || !s.Sessions.Now().Before(t.Expires) {
			return ErrTransferNotFound
		}
		if action == "revoke_transfer" {
			if !o.Role.Allows(domain.TransferOwnership) || a.UserID() != t.SenderID {
				return ErrForbidden
			}
		} else if o.Role != domain.Admin || a.UserID() != t.RecipientID {
			return ErrForbidden
		}
		if err := a.CloseTransfer(ctx, id, key); err != nil {
			return err
		}
		if action != "accept_transfer" {
			return nil
		}
		// The deferred owner constraint allows demotion first. Both roles and
		// invitations that the former owner can no longer issue change together.
		if err := a.SetMemberRole(ctx, id, t.SenderID, domain.Admin); err != nil {
			return err
		}
		if err := a.SetMemberRole(ctx, id, t.RecipientID, domain.Owner); err != nil {
			return err
		}
		if err := a.RecordAccess(ctx, id, "change_member_role", "membership", t.SenderID, true); err != nil {
			return err
		}
		return a.RecordAccess(ctx, id, "grant_owner", "membership", t.RecipientID, true)
	})
}

func (s *Staff) RequestOrganizationDeletion(ctx context.Context, session, id, name, password string) error {
	return withHashSlot(ctx, func() error {
		return s.change(ctx, session, id, change{"request_deletion", "organization", id}, func(a SessionAccess, o Organization, _ *change) error {
			if !o.Role.Allows(domain.DeleteOrganization) {
				return ErrForbidden
			}
			if name != o.Name {
				return ErrSettings
			}
			if err := confirmPassword(ctx, a, password); err != nil {
				return err
			}
			return a.RequestDeletion(ctx, id, s.Sessions.Now())
		})
	})
}

func (s *Staff) RestoreOrganization(ctx context.Context, session, id string) error {
	var denied error
	err := s.Sessions.WithSession(ctx, session, func(a SessionAccess) error {
		if !organization.ValidID(id) {
			return ErrOrganizationNotFound
		}
		role, requested, err := a.PendingDeletion(ctx, id)
		if err != nil {
			return err
		}
		now := s.Sessions.Now()
		if !role.Allows(domain.RestoreOrganization) {
			denied = ErrForbidden
		} else if !now.Before(requested.Add(DeletionPeriod)) {
			denied = ErrOrganizationNotFound
		} else if err := a.Restore(ctx, id, now); err != nil {
			return err
		}
		return a.RecordAccess(ctx, id, "restore_organization", "organization", id, denied == nil)
	})
	if err != nil {
		return err
	}
	return denied
}
