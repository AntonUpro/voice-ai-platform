package application

import (
	"cmp"
	"context"

	"github.com/AntonUpro/voice-ai-platform/internal/organization"
	agents "github.com/AntonUpro/voice-ai-platform/services/platform/internal/agents/domain"
	identity "github.com/AntonUpro/voice-ai-platform/services/platform/internal/identity/application"
	roles "github.com/AntonUpro/voice-ai-platform/services/platform/internal/identity/domain"
)

type Link struct {
	AgentID, ScenarioID, AgentTitle, ScenarioTitle string
	Connected, Default                             bool
	Speech                                         *agents.Speech
	Mode                                           string
}

type LinkOption struct {
	Link
	Incompatibility string
}

type Incompatibility string

func (e Incompatibility) Error() string { return string(e) }

func (l Link) reason(models agents.Catalog) string {
	if l.Mode != "scripted" && l.Mode != "hybrid" {
		return "Проверьте JSON и режим сценария"
	}
	return models.Incompatibility(l.Speech, Language, l.Mode == "hybrid")
}

type Links interface {
	Pairs(context.Context, string, string) ([]Link, error)
	ChangeLinkWithAudit(context.Context, Link, string) error
}

func (s Service) ListLinks(ctx context.Context, token, org, agent, scenario string) ([]LinkOption, error) {
	var out []LinkOption
	err := s.Repository.WithOrganization(ctx, token, org, false, func(role roles.Role, d Drafts) error {
		if !role.Allows(roles.ViewDrafts) {
			return identity.ErrForbidden
		}
		if (agent == "") == (scenario == "") {
			return ErrInvalid
		}
		if !organization.ValidID(cmp.Or(agent, scenario)) {
			return ErrNotFound
		}
		pairs, err := d.Pairs(ctx, agent, scenario)
		if err != nil {
			return err
		}
		catalog := s.Models.ForOrganization(org)
		for _, p := range pairs {
			if p.Connected || role.Allows(roles.EditAgentsAndScenarios) {
				out = append(out, LinkOption{p, p.reason(catalog)})
			}
		}
		return nil
	})
	return out, err
}

func (s Service) ChangeLink(ctx context.Context, token, org, agent, scenario, action string) error {
	return s.Repository.WithOrganization(ctx, token, org, true, func(role roles.Role, d Drafts) error {
		if !role.Allows(roles.EditAgentsAndScenarios) {
			return identity.ErrForbidden
		}
		if !organization.ValidID(agent) || !organization.ValidID(scenario) {
			return ErrNotFound
		}
		pairs, err := d.Pairs(ctx, agent, scenario)
		if err != nil {
			return err
		}
		if len(pairs) == 0 {
			return ErrNotFound
		}
		p := pairs[0]
		switch action {
		case "connect":
			if p.Connected {
				return nil
			}
		case "disconnect":
			if !p.Connected {
				return nil
			}
		case "set_default":
			if !p.Connected {
				return ErrState
			}
			if p.Default {
				return nil
			}
		case "clear_default":
			if !p.Default {
				return nil
			}
		default:
			return ErrInvalid
		}
		if action == "connect" || action == "set_default" {
			if reason := p.reason(s.Models.ForOrganization(org)); reason != "" {
				return Incompatibility(reason)
			}
		}
		return d.ChangeLinkWithAudit(ctx, p, action)
	})
}
