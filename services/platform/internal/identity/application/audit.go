package application

import (
	"context"
	"errors"
	"time"

	"github.com/AntonUpro/voice-ai-platform/internal/organization"
	"github.com/AntonUpro/voice-ai-platform/services/platform/internal/identity/domain"
)

var (
	ErrAuditPage        = errors.New("invalid audit page")
	ErrOwnsOrganization = errors.New("transfer ownership or wait for organization cleanup to be queued")
)

type AuditEvent struct {
	ID, OrganizationID, ActorID, Action, ObjectType, ObjectID string
	OccurredAt                                                time.Time
	Success                                                   bool
	ObjectVersion                                             *int32
	LinkedScenarioID                                          *string
}

type AuditPage struct {
	Events []AuditEvent
	Next   string
}

func (s *Sessions) ListAuditEvents(ctx context.Context, session, id string, size int, token string) (AuditPage, error) {
	var page AuditPage
	err := s.WithSession(ctx, session, func(a SessionAccess) error {
		if !organization.ValidID(id) {
			return ErrOrganizationNotFound
		}
		o, err := a.Organization(ctx, id, false)
		if err != nil {
			return err
		}
		if !o.Role.Allows(domain.ReadAudit) {
			return ErrForbidden
		}
		if size < 0 || size > 100 || (token != "" && !organization.ValidID(token)) {
			return ErrAuditPage
		}
		if size == 0 {
			size = 50
		}
		events, err := a.AuditEvents(ctx, id, size+1, token)
		if err != nil {
			return err
		}
		if len(events) > size {
			page.Next = events[size-1].ID
			events = events[:size]
		}
		page.Events = events
		return nil
	})
	return page, err
}

func (s *Sessions) DeleteAccount(ctx context.Context, session, password string) error {
	return withHashSlot(ctx, func() error {
		return s.WithSession(ctx, session, func(a SessionAccess) error {
			if err := confirmPassword(ctx, a, password); err != nil {
				return err
			}
			// The session holds the account lock, including against transfer acceptance.
			// Lock tenants in stable order and recheck membership after concurrent removals.
			ids, err := a.OwnMemberships(ctx)
			if err != nil {
				return err
			}
			for _, id := range ids {
				if err := a.LockOrganization(ctx, id); err != nil {
					return err
				}
				role, err := a.MemberRole(ctx, id, a.UserID())
				if errors.Is(err, ErrStaffNotFound) {
					continue
				}
				if err != nil {
					return err
				}
				if role == domain.Owner {
					return ErrOwnsOrganization
				}
				if err := a.SetMemberRole(ctx, id, a.UserID(), ""); err != nil {
					return err
				}
				if err := a.RecordAccess(ctx, id, "delete_account", "membership", a.UserID(), true); err != nil {
					return err
				}
			}
			return a.DeleteAccount(ctx)
		})
	})
}
