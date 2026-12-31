package application

import (
	"context"
	"errors"
	"strings"
	"time"
	_ "time/tzdata"

	"github.com/AntonUpro/voice-ai-platform/internal/organization"
	"github.com/AntonUpro/voice-ai-platform/services/platform/internal/identity/domain"
)

var (
	ErrOrganizationNotFound = errors.New("organization not found")
	ErrForbidden            = errors.New("insufficient permissions")
	ErrSettings             = errors.New("invalid organization settings")
)

type Organization struct {
	ID, Name, Timezone string
	Role               domain.Role
	Status             string
}

type OrganizationAccess interface {
	CreateOrganization(context.Context, string, string) (Organization, error)
	ListOrganizations(context.Context) ([]Organization, error)
	// For writes lock both the organization and current membership until commit.
	Organization(ctx context.Context, id string, forUpdate bool) (Organization, error)
	SaveSettings(context.Context, Organization) error
	RecordSettingsChange(context.Context, string, bool) error
}

func validSettings(name, zone string) bool {
	if name == "" || strings.ContainsRune(name, 0) || zone == "" || zone == "Local" || strings.ContainsRune(zone, 0) {
		return false
	}
	_, err := time.LoadLocation(zone)
	return err == nil
}

func (s *Sessions) CreateOrganization(ctx context.Context, token, name, zone string) (Organization, error) {
	var out Organization
	err := s.WithSession(ctx, token, func(a SessionAccess) error {
		name = strings.TrimSpace(name)
		if zone == "" {
			zone = "Europe/Moscow"
		}
		if !validSettings(name, zone) {
			return ErrSettings
		}
		var err error
		out, err = a.CreateOrganization(ctx, name, zone)
		return err
	})
	return out, err
}

func (s *Sessions) ListOrganizations(ctx context.Context, token string) ([]Organization, error) {
	var out []Organization
	err := s.WithSession(ctx, token, func(a SessionAccess) error {
		var err error
		out, err = a.ListOrganizations(ctx)
		return err
	})
	return out, err
}

func (s *Sessions) GetOrganization(ctx context.Context, token, id string) (Organization, error) {
	var out Organization
	err := s.WithSession(ctx, token, func(a SessionAccess) error {
		if !organization.ValidID(id) {
			return ErrOrganizationNotFound
		}
		o, err := a.Organization(ctx, id, false)
		if err != nil {
			return err
		}
		if !o.Role.Allows(domain.ViewSettings) {
			return ErrForbidden
		}
		out = o
		return nil
	})
	return out, err
}

func (s *Sessions) UpdateOrganization(ctx context.Context, token, id string, name, zone *string) (Organization, error) {
	var out Organization
	var denied bool
	err := s.WithSession(ctx, token, func(a SessionAccess) error {
		if !organization.ValidID(id) {
			return ErrOrganizationNotFound
		}
		o, err := a.Organization(ctx, id, true)
		if err != nil {
			return err
		}
		if !o.Role.Allows(domain.EditSettings) {
			// Commit the denied attempt before returning 403.
			denied = true
			return a.RecordSettingsChange(ctx, id, false)
		}
		if name != nil {
			o.Name = strings.TrimSpace(*name)
		}
		if zone != nil {
			o.Timezone = *zone
		}
		if (name == nil && zone == nil) || !validSettings(o.Name, o.Timezone) {
			return ErrSettings
		}
		if err := a.SaveSettings(ctx, o); err != nil {
			return err
		}
		out = o
		return a.RecordSettingsChange(ctx, id, true)
	})
	if err == nil && denied {
		err = ErrForbidden
	}
	return out, err
}
