package application

import (
	"context"
	"reflect"
	"strings"
	"time"

	"github.com/AntonUpro/voice-ai-platform/internal/organization"
	agents "github.com/AntonUpro/voice-ai-platform/services/platform/internal/agents/domain"
	identity "github.com/AntonUpro/voice-ai-platform/services/platform/internal/identity/application"
	"github.com/AntonUpro/voice-ai-platform/services/platform/internal/identity/domain"
)

// Configuration contains only settings used in a conversation.
type Configuration struct {
	Name   string
	Speech *agents.Speech
	agents.Behavior
}

type Version struct {
	Configuration
	Number          int32
	Author, Comment string
	PublishedAt     time.Time
}

func (a Agent) Configuration() Configuration {
	return Configuration{a.Name, a.Speech, a.Behavior}
}

func (a Agent) HasUnpublishedChanges() bool {
	return a.Published == nil || !reflect.DeepEqual(a.Configuration(), a.Published.Configuration)
}

func (s Service) Compatible(org string, a Agent) bool {
	return a.Speech != nil && s.Models.ForOrganization(org).Accepts(*a.Speech) && a.Behavior.Valid()
}

func (s Service) Publish(ctx context.Context, token, org, id string, revision int32, comment string) (Agent, error) {
	var out Agent
	err := s.Repository.WithOrganization(ctx, token, org, true, func(role domain.Role, d Drafts) error {
		if !role.Allows(domain.EditAgentsAndScenarios) {
			return identity.ErrForbidden
		}
		if !organization.ValidID(id) {
			return ErrNotFound
		}
		if revision <= 0 || !agents.ValidPublicationComment(comment) {
			return ErrInvalid
		}
		// Saves and publications hold the same organization lock until commit.
		a, err := d.Get(ctx, id)
		if err != nil {
			return err
		}
		if a.Archived {
			return ErrState
		}
		if a.Revision != revision {
			return ErrConflict
		}
		if !a.HasUnpublishedChanges() {
			out = a
			return nil
		}
		if !s.Compatible(org, a) {
			return ErrSpeech
		}
		out, err = d.PublishWithAudit(ctx, a, strings.TrimSpace(comment))
		return err
	})
	return out, err
}

// Viewers get only the published settings and current cabinet metadata.
func (a Agent) visibleTo(role domain.Role) (Agent, bool) {
	if role.Allows(domain.ViewDrafts) {
		return a, true
	}
	v := a.Published
	if v == nil {
		return Agent{}, false
	}
	return Agent{ID: a.ID, Title: a.Title, Description: a.Description, Name: v.Name, Speech: v.Speech, Behavior: v.Behavior, Published: v}, true
}

func (s Service) Version(ctx context.Context, token, org, id string, number int32) (Version, error) {
	var out Version
	err := s.Repository.WithOrganization(ctx, token, org, false, func(role domain.Role, d Drafts) error {
		if !role.Allows(domain.ViewDrafts) {
			return identity.ErrForbidden
		}
		if !organization.ValidID(id) || number < 1 {
			return ErrNotFound
		}
		var err error
		out, err = d.Version(ctx, id, number)
		return err
	})
	return out, err
}

func (s Service) Restore(ctx context.Context, token, org, id string, number, revision int32) (Agent, error) {
	var out Agent
	err := s.Repository.WithOrganization(ctx, token, org, true, func(role domain.Role, d Drafts) error {
		if !role.Allows(domain.EditAgentsAndScenarios) {
			return identity.ErrForbidden
		}
		if !organization.ValidID(id) || number < 1 {
			return ErrNotFound
		}
		if revision < 1 {
			return ErrInvalid
		}
		draft, err := d.Get(ctx, id)
		if err != nil {
			return err
		}
		if draft.Archived {
			return ErrState
		}
		if draft.Revision != revision {
			return ErrConflict
		}
		v, err := d.Version(ctx, id, number)
		if err != nil {
			return err
		}
		draft.Name, draft.Speech, draft.Behavior = v.Name, v.Speech, v.Behavior
		out, err = d.RestoreWithAudit(ctx, draft, number)
		return err
	})
	return out, err
}
