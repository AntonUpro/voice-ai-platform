package application

import (
	"cmp"
	"context"

	"github.com/AntonUpro/voice-ai-platform/internal/organization"
	agents "github.com/AntonUpro/voice-ai-platform/services/platform/internal/agents/application"
	identity "github.com/AntonUpro/voice-ai-platform/services/platform/internal/identity/application"
	roles "github.com/AntonUpro/voice-ai-platform/services/platform/internal/identity/domain"
)

type LaunchOption struct {
	AgentID, ScenarioID, AgentTitle, ScenarioTitle string
	AgentVersion, ScenarioVersion                  int32
	Default                                        bool
}

type LaunchOptions struct {
	Options       []LaunchOption
	CanTestDrafts bool
}

type Selection struct {
	AgentID, ScenarioID           string
	AgentVersion, ScenarioVersion int32
	TestOnly                      bool
}

// LaunchSnapshot contains execution settings only. A zero version refers to
// the saved revision read in the same statement as the other settings.
type LaunchSnapshot struct {
	Selection
	Agent                           agents.Configuration
	Scenario                        Configuration
	AgentRevision, ScenarioRevision int32
	GraphID                         string
}

type LaunchReader interface {
	LaunchOptions(ctx context.Context, agent, scenario string, currentOnly bool) ([]LaunchOption, error)
	LoadLaunch(ctx context.Context, q Selection, currentOnly bool) (LaunchSnapshot, error)
}

func (s Service) ListLaunchOptions(ctx context.Context, token, org, agent, scenario string) (LaunchOptions, error) {
	var out LaunchOptions
	err := s.Repository.WithOrganization(ctx, token, org, false, func(role roles.Role, d Drafts) error {
		if !role.Allows(roles.SimulateText) {
			return identity.ErrForbidden
		}
		if (agent == "") == (scenario == "") {
			return ErrInvalid
		}
		if !organization.ValidID(cmp.Or(agent, scenario)) {
			return ErrNotFound
		}
		out.CanTestDrafts = role.Allows(roles.ViewDrafts)
		var err error
		out.Options, err = d.LaunchOptions(ctx, agent, scenario, !out.CanTestDrafts)
		return err
	})
	return out, err
}

func (s Service) PrepareLaunch(ctx context.Context, token, org string, q Selection) (LaunchSnapshot, error) {
	var out LaunchSnapshot
	err := s.Repository.WithOrganization(ctx, token, org, false, func(role roles.Role, d Drafts) error {
		if !role.Allows(roles.SimulateText) {
			return identity.ErrForbidden
		}
		if !organization.ValidID(q.ScenarioID) || q.AgentID != "" && !organization.ValidID(q.AgentID) {
			return ErrNotFound
		}
		if q.AgentVersion < 0 || q.ScenarioVersion < 0 || q.AgentID == "" && q.AgentVersion != 0 {
			return ErrInvalid
		}
		currentOnly := !role.Allows(roles.ViewDrafts)
		if q.AgentVersion == 0 || q.ScenarioVersion == 0 {
			if currentOnly {
				return identity.ErrForbidden
			}
			if !q.TestOnly {
				return ErrInvalid
			}
		}
		snapshot, err := d.LoadLaunch(ctx, q, currentOnly)
		if err != nil {
			return err
		}
		if snapshot.Scenario.Mode != "scripted" && snapshot.Scenario.Mode != "hybrid" {
			return Incompatibility("Проверьте режим сценария")
		}
		if q.AgentID != "" {
			if !snapshot.Agent.Behavior.Valid() {
				return Incompatibility("Проверьте настройки поведения агента")
			}
			if reason := s.Models.ForOrganization(org).Incompatibility(snapshot.Agent.Speech, snapshot.Scenario.Language, snapshot.Scenario.Mode == "hybrid"); reason != "" {
				return Incompatibility(reason)
			}
		}
		snapshot.Selection = q
		out = snapshot
		return nil
	})
	if err != nil {
		return LaunchSnapshot{}, err
	}
	return out, nil
}
