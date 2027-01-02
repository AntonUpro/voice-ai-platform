package application

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/AntonUpro/voice-ai-platform/internal/organization"
	agents "github.com/AntonUpro/voice-ai-platform/services/platform/internal/agents/domain"
	identity "github.com/AntonUpro/voice-ai-platform/services/platform/internal/identity/application"
	"github.com/AntonUpro/voice-ai-platform/services/platform/internal/identity/domain"
)

var (
	ErrSample   = errors.New("voice sample unavailable")
	ErrNotFound = errors.New("agent not found")
	ErrInvalid  = errors.New("invalid agent details")
	ErrSpeech   = errors.New("incompatible or unavailable agent speech")
	ErrState    = errors.New("operation unavailable in current agent state")
	ErrConflict = errors.New("agent draft has changed")
)

type Agent struct {
	ID, Title, Name, Description string
	Revision                     int32
	Speech                       *agents.Speech
	agents.Behavior
	UpdatedAt     time.Time
	UpdatedBy     string
	Published     *Version
	Archived      bool
	ScenarioCount int32
}

type Repository interface {
	FinishPreview(ctx context.Context, org, id string, used bool) error
	WithOrganization(ctx context.Context, token, org string, write bool, fn func(domain.Role, Drafts) error) error
}

type Drafts interface {
	TestingUsage(context.Context) (TestingReport, error)
	ReplaceLimits(context.Context, TestingLimits) error
	ReservePreview(ctx context.Context, requestID, model, unit string, quantity int) (string, error)
	SetArchivedWithAudit(context.Context, string, bool) error
	DeleteWithAudit(context.Context, string) error
	List(context.Context, bool) ([]Agent, error)
	Get(context.Context, string) (Agent, error)
	CreateWithAudit(context.Context, Agent) (Agent, error)
	Version(context.Context, string, int32) (Version, error)
	RestoreWithAudit(context.Context, Agent, int32) (Agent, error)
	PublishWithAudit(context.Context, Agent, string) (Agent, error)
	Update(context.Context, Agent) (Agent, error)
}

type Service struct {
	Synthesizer Synthesizer
	Repository  Repository
	Models      agents.Catalog
}

func (s Service) Catalog(ctx context.Context, token, org string) (agents.Catalog, error) {
	var models agents.Catalog
	err := s.Repository.WithOrganization(ctx, token, org, false, func(role domain.Role, _ Drafts) error {
		if !role.Allows(domain.ViewAgentsAndScenarios) {
			return identity.ErrForbidden
		}
		models = s.Models.ForOrganization(org)
		return nil
	})
	return models, err
}

func (s Service) VoiceSample(ctx context.Context, token, org, tts, voice string) ([]byte, error) {
	models, err := s.Catalog(ctx, token, org)
	if err != nil {
		return nil, err
	}
	v, ok := models.Voice(tts, voice)
	if !ok || len(v.WAV) == 0 {
		return nil, ErrSample
	}
	return v.WAV, nil
}

func (s Service) List(ctx context.Context, token, org string, archived bool) ([]Agent, error) {
	var out []Agent
	err := s.Repository.WithOrganization(ctx, token, org, false, func(role domain.Role, d Drafts) error {
		if archived && !role.Allows(domain.EditAgentsAndScenarios) {
			return identity.ErrForbidden
		}
		if !role.Allows(domain.ViewAgentsAndScenarios) {
			return identity.ErrForbidden
		}
		items, err := d.List(ctx, archived)
		if err != nil {
			return err
		}
		for _, a := range items {
			if visible, ok := a.visibleTo(role); ok {
				out = append(out, visible)
			}
		}
		return nil
	})
	return out, err
}

func (s Service) Get(ctx context.Context, token, org, id string) (Agent, error) {
	var out Agent
	err := s.Repository.WithOrganization(ctx, token, org, false, func(role domain.Role, d Drafts) error {
		if !role.Allows(domain.ViewAgentsAndScenarios) || !organization.ValidID(id) {
			return ErrNotFound
		}
		a, err := d.Get(ctx, id)
		if err != nil {
			return err
		}
		if a.Archived && !role.Allows(domain.EditAgentsAndScenarios) {
			return ErrNotFound
		}
		var ok bool
		out, ok = a.visibleTo(role)
		if !ok {
			return ErrNotFound
		}
		return nil
	})
	return out, err
}

func (s Service) Save(ctx context.Context, token, org string, a Agent) (Agent, error) {
	var out Agent
	err := s.Repository.WithOrganization(ctx, token, org, true, func(role domain.Role, d Drafts) error {
		if !role.Allows(domain.EditAgentsAndScenarios) {
			return identity.ErrForbidden
		}
		if a.Speech != nil && !s.Models.ForOrganization(org).Accepts(*a.Speech) {
			return ErrSpeech
		}
		a.Title = strings.TrimSpace(a.Title)
		a.Name = strings.TrimSpace(a.Name)
		if !a.Behavior.Valid() || !agents.ValidDetails(a.Title, a.Name, a.Description) {
			return ErrInvalid
		}
		var err error
		if a.ID == "" && a.Revision == 0 {
			out, err = d.CreateWithAudit(ctx, a)
		} else {
			if !organization.ValidID(a.ID) {
				return ErrNotFound
			}
			if a.Revision <= 0 {
				return ErrInvalid
			}
			out, err = d.Update(ctx, a)
		}
		return err
	})
	return out, err
}

// WithOrganization serializes both decisions with saves and publication.
func (s Service) SetArchived(ctx context.Context, token, org, id string, archived bool) error {
	return s.Repository.WithOrganization(ctx, token, org, true, func(role domain.Role, d Drafts) error {
		if !role.Allows(domain.EditAgentsAndScenarios) {
			return identity.ErrForbidden
		}
		if !organization.ValidID(id) {
			return ErrNotFound
		}
		current, err := d.Get(ctx, id)
		if err != nil {
			return err
		}
		if current.Published == nil {
			return ErrState
		}
		if current.Archived == archived {
			return nil
		}
		return d.SetArchivedWithAudit(ctx, id, archived)
	})
}

func (s Service) Delete(ctx context.Context, token, org, id string, revision int32) error {
	return s.Repository.WithOrganization(ctx, token, org, true, func(role domain.Role, d Drafts) error {
		if !role.Allows(domain.EditAgentsAndScenarios) {
			return identity.ErrForbidden
		}
		if !organization.ValidID(id) {
			return ErrNotFound
		}
		current, err := d.Get(ctx, id)
		if err != nil {
			return err
		}
		if current.Published != nil {
			return ErrState
		}
		if revision < 1 {
			return ErrInvalid
		}
		if current.Revision != revision {
			return ErrConflict
		}
		return d.DeleteWithAudit(ctx, id)
	})
}
