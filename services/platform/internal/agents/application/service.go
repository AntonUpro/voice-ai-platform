package application

import (
	"context"
	"errors"
	"strings"
	"unicode/utf8"

	"github.com/AntonUpro/voice-ai-platform/internal/organization"
	identity "github.com/AntonUpro/voice-ai-platform/services/platform/internal/identity/application"
	"github.com/AntonUpro/voice-ai-platform/services/platform/internal/identity/domain"
)

var (
	ErrNotFound = errors.New("agent not found")
	ErrInvalid  = errors.New("invalid agent details")
	ErrConflict = errors.New("agent draft has changed")
)

type Agent struct {
	ID, Title, Name, Description string
	Revision                     int32
}

type Repository interface {
	WithOrganization(ctx context.Context, token, org string, write bool, fn func(domain.Role, Drafts) error) error
}

type Drafts interface {
	List(context.Context) ([]Agent, error)
	Get(context.Context, string) (Agent, error)
	CreateWithAudit(context.Context, Agent) (Agent, error)
	Update(context.Context, Agent) (Agent, error)
}

type Service struct{ Repository Repository }

func (s Service) List(ctx context.Context, token, org string) ([]Agent, error) {
	var out []Agent
	err := s.Repository.WithOrganization(ctx, token, org, false, func(role domain.Role, d Drafts) error {
		if !role.Allows(domain.ViewDrafts) {
			return nil
		}
		var err error
		out, err = d.List(ctx)
		return err
	})
	return out, err
}

func (s Service) Get(ctx context.Context, token, org, id string) (Agent, error) {
	var out Agent
	err := s.Repository.WithOrganization(ctx, token, org, false, func(role domain.Role, d Drafts) error {
		if !role.Allows(domain.ViewDrafts) || !organization.ValidID(id) {
			return ErrNotFound
		}
		var err error
		out, err = d.Get(ctx, id)
		return err
	})
	return out, err
}

func validText(value string, limit int) bool {
	return !strings.ContainsRune(value, 0) && utf8.RuneCountInString(value) <= limit
}

func (s Service) Save(ctx context.Context, token, org string, a Agent) (Agent, error) {
	var out Agent
	err := s.Repository.WithOrganization(ctx, token, org, true, func(role domain.Role, d Drafts) error {
		if !role.Allows(domain.EditAgentsAndScenarios) {
			return identity.ErrForbidden
		}
		a.Title = strings.TrimSpace(a.Title)
		a.Name = strings.TrimSpace(a.Name)
		if a.Title == "" || !validText(a.Title, 256) || !validText(a.Name, 256) || !validText(a.Description, 4096) {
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
