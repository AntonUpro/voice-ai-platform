package application

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"unicode/utf8"

	"github.com/AntonUpro/voice-ai-platform/internal/dialogue"
	"github.com/AntonUpro/voice-ai-platform/internal/organization"
	identity "github.com/AntonUpro/voice-ai-platform/services/platform/internal/identity/application"
	roles "github.com/AntonUpro/voice-ai-platform/services/platform/internal/identity/domain"
	"github.com/AntonUpro/voice-ai-platform/services/platform/internal/scenarios/domain"
)

var (
	ErrInvalid  = errors.New("invalid scenario draft")
	ErrNotFound = errors.New("scenario not found")
	ErrConflict = errors.New("scenario draft has changed")
)

type Summary struct {
	ID, Title, TemplateID, Mode string
	Revision                    int32
}

type Draft struct {
	Summary
	Graph            domain.Graph
	Variables        []dialogue.Variable
	OrganizationName string
}

type Repository interface {
	WithOrganization(context.Context, string, string, bool, func(roles.Role, Drafts) error) error
}

type Drafts interface {
	List(context.Context) ([]Summary, error)
	AgentName(context.Context, string) (string, error)
	Get(context.Context, string) (Draft, error)
	Update(context.Context, Draft) (Draft, error)
	CreateWithAudit(context.Context, Draft) (Draft, error)
}

type Service struct{ Repository Repository }

func validTitle(title string) bool {
	return title != "" && !strings.ContainsRune(title, 0) && utf8.RuneCountInString(title) <= 256
}

func (s Service) Create(ctx context.Context, token, org, template, title string) (Draft, error) {
	var out Draft
	err := s.Repository.WithOrganization(ctx, token, org, true, func(role roles.Role, d Drafts) error {
		if !role.Allows(roles.EditAgentsAndScenarios) {
			return identity.ErrForbidden
		}
		title = strings.TrimSpace(title)
		if template != domain.OrderTemplate || !validTitle(title) {
			return ErrInvalid
		}
		graph := domain.Order()
		var err error
		out, err = d.CreateWithAudit(ctx, Draft{Summary: Summary{Title: title, TemplateID: template, Mode: graph.Mode}, Graph: graph})
		return err
	})
	return out, err
}

type List struct {
	Scenarios []Summary
	CanCreate bool
}

func (s Service) List(ctx context.Context, token, org string) (List, error) {
	var out List
	err := s.Repository.WithOrganization(ctx, token, org, false, func(role roles.Role, d Drafts) error {
		if !role.Allows(roles.ViewDrafts) {
			return nil
		}
		out.CanCreate = role.Allows(roles.EditAgentsAndScenarios)
		var err error
		out.Scenarios, err = d.List(ctx)
		return err
	})
	return out, err
}

func (s Service) Get(ctx context.Context, token, org, id string) (Draft, error) {
	draft, _, err := s.read(ctx, token, org, id, "")
	return draft, err
}

func (s Service) read(ctx context.Context, token, org, id, agentID string) (Draft, string, error) {
	var out Draft
	var agentName string
	err := s.Repository.WithOrganization(ctx, token, org, false, func(role roles.Role, d Drafts) error {
		if !role.Allows(roles.ViewDrafts) || !organization.ValidID(id) {
			return ErrNotFound
		}
		var err error
		out, err = d.Get(ctx, id)
		if err != nil || agentID == "" {
			return err
		}
		if !organization.ValidID(agentID) {
			return ErrNotFound
		}
		agentName, err = d.AgentName(ctx, agentID)
		return err
	})
	return out, agentName, err
}

type Edit struct {
	ID, Title        string
	ExpectedRevision int32
	Texts            *domain.Texts
	Results          map[string]dialogue.Result
	Variables        []dialogue.Variable
}

func (s Service) Update(ctx context.Context, token, org string, e Edit) (Draft, error) {
	var out Draft
	err := s.Repository.WithOrganization(ctx, token, org, true, func(role roles.Role, d Drafts) error {
		if !role.Allows(roles.EditAgentsAndScenarios) {
			return identity.ErrForbidden
		}
		if !organization.ValidID(e.ID) {
			return ErrNotFound
		}
		title := strings.TrimSpace(e.Title)
		if !validTitle(title) || e.ExpectedRevision < 1 || e.Texts == nil || e.Texts.ContainsNull() {
			return ErrInvalid
		}
		current, err := d.Get(ctx, e.ID)
		if err != nil {
			return err
		}
		if current.Revision != e.ExpectedRevision {
			return ErrConflict
		}
		if e.Variables != nil {
			if dialogue.ValidateVariables(e.Variables) != nil {
				return ErrInvalid
			}
			current.Variables = e.Variables
		}
		for id, result := range e.Results {
			node := current.Graph.Nodes[id]
			if node == nil || node.Type != "finish" || strings.ContainsRune(result.Code, 0) || strings.ContainsRune(result.Name, 0) {
				return ErrInvalid
			}
			node.Result = &result
		}
		current.Title = title
		current.Graph.SetTexts(*e.Texts)
		out, err = d.Update(ctx, current)
		return err
	})
	return out, err
}

type Preview struct {
	Replies map[string]string
	Problem *dialogue.Problem
}

type PreviewInput struct {
	ScenarioID, AgentID string
	ExpectedRevision    int32
	Values              map[string]string
}

func (s Service) Preview(ctx context.Context, token, org string, input PreviewInput) (Preview, error) {
	draft, agentName, err := s.read(ctx, token, org, input.ScenarioID, input.AgentID)
	if err != nil {
		return Preview{}, err
	}
	if draft.Revision != input.ExpectedRevision {
		return Preview{}, ErrConflict
	}
	raw, err := json.Marshal(draft.Graph)
	if err != nil {
		return Preview{}, err
	}
	template, err := dialogue.Compile(raw)
	if err != nil {
		if problem, ok := errors.AsType[*dialogue.Problem](err); ok {
			return Preview{Problem: problem}, nil
		}
		return Preview{Problem: &dialogue.Problem{Message: "Заполните все реплики и проверьте обозначения переменных"}}, nil
	}
	if input.AgentID == "" {
		agentName = "Алиса"
	}
	scenario, problem := template.Prepare(draft.Variables, input.Values, dialogue.SystemValues{Agent: agentName, Organization: draft.OrganizationName})
	if problem != nil {
		return Preview{Problem: problem}, nil
	}
	return Preview{Replies: domain.OrderReplies(scenario)}, nil
}
