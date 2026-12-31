package application

import (
	"context"
	"errors"

	"github.com/AntonUpro/voice-ai-platform/internal/organization"
	"github.com/AntonUpro/voice-ai-platform/services/platform/internal/identity/domain"
	mail "github.com/AntonUpro/voice-ai-platform/services/platform/internal/mail/application"
)

var (
	ErrStaffNotFound     = errors.New("member or invitation not found")
	ErrInvalidInvitation = errors.New("invalid invitation")
	ErrAlreadyInvited    = errors.New("already a member or invited")
)

type Staff struct {
	Sessions   *Sessions
	Queue      *mail.Queue
	Origin     string
	DailyLimit int
}

type Member struct {
	UserID, Name, Email string
	Role                domain.Role
}

type StaffAccess interface {
	OwnershipAccess
	InvitationAccess
	UserID() string
	Members(context.Context, string) ([]Member, error)
	MemberRole(context.Context, string, string) (domain.Role, error)
	// An empty role ends membership. Invalidate outstanding invitations atomically.
	SetMemberRole(context.Context, string, string, domain.Role) error
	RecordAccess(context.Context, string, string, string, string, bool) error
}

func (s *Staff) ListMembers(ctx context.Context, session, id string) ([]Member, error) {
	var result []Member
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
		result, err = a.Members(ctx, id)
		return err
	})
	return result, err
}

type change struct {
	action, kind, object string
}

// Only permission, confirmation and limit failures detected before mutation may commit a denial.
func (s *Staff) change(ctx context.Context, session, id string, event change, apply func(SessionAccess, Organization, *change) error) error {
	var denied error
	err := s.Sessions.WithSession(ctx, session, func(a SessionAccess) error {
		if !organization.ValidID(id) {
			return ErrOrganizationNotFound
		}
		o, err := a.Organization(ctx, id, true)
		if err != nil {
			return err
		}
		if event.object == "" {
			event.object = id
		}
		err = apply(a, o, &event)
		if errors.Is(err, ErrForbidden) || errors.Is(err, ErrRateLimited) || errors.Is(err, ErrCurrentPassword) || errors.Is(err, ErrSettings) {
			denied = err
		} else if err != nil {
			return err
		}
		return a.RecordAccess(ctx, id, event.action, event.kind, event.object, denied == nil)
	})
	if err != nil {
		return err
	}
	return denied
}

func (s *Staff) ChangeMemberRole(ctx context.Context, session, id, user string, role domain.Role) error {
	return s.editMember(ctx, session, id, user, &role)
}

func (s *Staff) RemoveMember(ctx context.Context, session, id, user string) error {
	return s.editMember(ctx, session, id, user, nil)
}

func (s *Staff) LeaveOrganization(ctx context.Context, session, id string) error {
	return s.change(ctx, session, id, change{action: "leave_organization", kind: "membership"}, func(a SessionAccess, o Organization, e *change) error {
		e.object = a.UserID()
		if o.Role == domain.Owner {
			return ErrForbidden
		}
		return a.SetMemberRole(ctx, id, e.object, "")
	})
}

func (s *Staff) editMember(ctx context.Context, session, id, user string, next *domain.Role) error {
	action := "remove_member"
	if next != nil {
		action = "change_member_role"
	}
	return s.change(ctx, session, id, change{action, "membership", user}, func(a SessionAccess, o Organization, _ *change) error {
		if !organization.ValidID(user) {
			return ErrStaffNotFound
		}
		if !o.Role.Allows(domain.ManageStaff) {
			return ErrForbidden
		}
		current, err := a.MemberRole(ctx, id, user)
		if err != nil {
			return err
		}
		if !o.Role.CanManage(current) {
			return ErrForbidden
		}
		if next == nil {
			return a.SetMemberRole(ctx, id, user, "")
		}
		if !o.Role.CanManage(*next) {
			return ErrForbidden
		}
		return a.SetMemberRole(ctx, id, user, *next)
	})
}
