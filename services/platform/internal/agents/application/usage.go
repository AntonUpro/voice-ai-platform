package application

import (
	"context"
	"errors"

	identity "github.com/AntonUpro/voice-ai-platform/services/platform/internal/identity/application"
	"github.com/AntonUpro/voice-ai-platform/services/platform/internal/identity/domain"
)

var (
	ErrAgentLimit       = errors.New("Достигнут лимит агентов организации.")
	ErrDuplicatePreview = errors.New("Этот запрос синтеза уже принят.")
	ErrLimits           = errors.New("Укажите неотрицательные лимиты организации.")
)

type TestingLimits struct {
	Agents, Scenarios, Simulations int32
	Characters, Tokens             *int64
}

type Usage struct {
	Purpose, Model, Unit string
	Quantity             int64
	CostRUB              *string
}

type TestingReport struct {
	Limits TestingLimits
	Usage  []Usage
}

func (s Service) TestingUsage(ctx context.Context, token, org string) (TestingReport, error) {
	var out TestingReport
	err := s.Repository.WithOrganization(ctx, token, org, false, func(role domain.Role, d Drafts) error {
		if role != domain.Owner {
			return identity.ErrForbidden
		}
		var err error
		out, err = d.TestingUsage(ctx)
		return err
	})
	return out, err
}

func (s Service) UpdateTestingLimits(ctx context.Context, token, org string, l TestingLimits) error {
	return s.Repository.WithOrganization(ctx, token, org, true, func(role domain.Role, d Drafts) error {
		if role != domain.Owner {
			return identity.ErrForbidden
		}
		if l.Agents < 0 || l.Scenarios < 0 || l.Simulations < 0 || l.Characters != nil && *l.Characters < 0 || l.Tokens != nil && *l.Tokens < 0 {
			return ErrLimits
		}
		return d.ReplaceLimits(ctx, l)
	})
}
