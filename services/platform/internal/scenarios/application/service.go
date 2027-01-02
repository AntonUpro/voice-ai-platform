package application

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/AntonUpro/voice-ai-platform/internal/dialogue"
	"github.com/AntonUpro/voice-ai-platform/internal/organization"
	agents "github.com/AntonUpro/voice-ai-platform/services/platform/internal/agents/domain"
	identity "github.com/AntonUpro/voice-ai-platform/services/platform/internal/identity/application"
	roles "github.com/AntonUpro/voice-ai-platform/services/platform/internal/identity/domain"
	"github.com/AntonUpro/voice-ai-platform/services/platform/internal/scenarios/domain"
)

var (
	ErrScenarioLimit = errors.New("Достигнут лимит сценариев организации.")
	ErrInvalid       = errors.New("invalid scenario draft")
	ErrNotFound      = errors.New("scenario not found")
	ErrState         = errors.New("operation unavailable in current scenario state")
	ErrConflict      = errors.New("scenario draft has changed")
)

type Summary struct {
	ID, Title, TemplateID, Mode string
	Revision                    int32
	// Version is the published number, zero before the first publication.
	Version    int32
	Archived   bool
	Changed    bool
	AgentCount int32
}

// Draft keeps the graph as stored. Source is set while the editor text is not a
// usable graph, and Graph then holds the last usable one.
type Draft struct {
	Summary
	Graph, Editor    []byte
	Source           *string
	Variables        []dialogue.Variable
	OrganizationName string
	UpdatedAt        time.Time
	UpdatedBy        string
	Published        *Version
}

// Form returns the graph for the order form while it still fits the template.
func (d Draft) Form() (domain.Graph, bool) {
	if d.Source != nil {
		return domain.Graph{}, false
	}
	return domain.Form(d.Graph)
}

// Text returns the text for the JSON editor.
func (d Draft) Text() (string, error) {
	if d.Source != nil {
		return *d.Source, nil
	}
	return domain.Text(d.Graph, d.Editor)
}

// setSource stores text that parses, or keeps it verbatim for later repair.
func (d *Draft) setSource(text string) {
	graph, editor, err := domain.Split(text)
	if err != nil {
		d.Source = &text
		return
	}
	if editor == nil {
		editor = []byte("{}")
	}
	d.Graph, d.Editor, d.Source = graph, editor, nil
}

type Repository interface {
	FinishClassification(context.Context, string, string, int) error
	WithOrganization(context.Context, string, string, bool, func(roles.Role, Drafts) error) error
}

type Drafts interface {
	LaunchReader
	Simulations
	Links
	SetArchivedWithAudit(context.Context, string, bool) error
	DeleteWithAudit(context.Context, string) error
	ListPublished(context.Context) ([]Summary, error)
	List(context.Context, bool) ([]Summary, error)
	AgentName(context.Context, string) (string, error)
	Get(context.Context, string) (Draft, error)
	Update(context.Context, Draft) (Draft, error)
	CreateWithAudit(context.Context, Draft) (Draft, error)
	Version(context.Context, string, int32) (Version, error)
	RestoreWithAudit(context.Context, Draft, int32) (Draft, error)
	PublishWithAudit(context.Context, Draft, Configuration, string) (Draft, error)
}

type Service struct {
	Classify   func(context.Context, string, string, dialogue.Question, string) (dialogue.Intent, int, error)
	Repository Repository
	Models     agents.Catalog
	// Now is optional so tests can control deadlines and durations.
	Now func() time.Time
}

func (s Service) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

func validTitle(title string) bool {
	return title != "" && !strings.ContainsRune(title, 0) && utf8.RuneCountInString(title) <= 256
}

const CustomTemplate = "custom"

func validSource(text string) bool {
	return len(text) <= domain.MaxSource && !strings.ContainsRune(text, 0)
}

func (s Service) Create(ctx context.Context, token, org, template, title, source string) (Draft, error) {
	var out Draft
	err := s.Repository.WithOrganization(ctx, token, org, true, func(role roles.Role, d Drafts) error {
		if !role.Allows(roles.EditAgentsAndScenarios) {
			return identity.ErrForbidden
		}
		title = strings.TrimSpace(title)
		if !validTitle(title) || !validSource(source) {
			return ErrInvalid
		}
		draft := Draft{Summary: Summary{Title: title, TemplateID: template}, Editor: []byte("{}"), Variables: []dialogue.Variable{}}
		switch {
		case template == domain.OrderTemplate && source == "":
			graph, err := json.Marshal(domain.Order())
			if err != nil {
				return err
			}
			draft.Graph = graph
		case template == CustomTemplate && source == "":
			draft.Graph = domain.Minimal()
		case template == CustomTemplate:
			draft.Graph = []byte("{}")
			draft.setSource(source)
		default:
			return ErrInvalid
		}
		var err error
		out, err = d.CreateWithAudit(ctx, draft)
		return err
	})
	return out, err
}

type Snapshot struct {
	Source string
	Edit   Edit
}

// Duplicate starts an independent draft from the current one. Only a draft of
// the same organization is visible, so another organization's ID is not found.
func (s Service) Duplicate(ctx context.Context, token, org, id, title string, snapshot *Snapshot) (Draft, error) {
	var out Draft
	err := s.Repository.WithOrganization(ctx, token, org, true, func(role roles.Role, d Drafts) error {
		if !role.Allows(roles.EditAgentsAndScenarios) {
			return identity.ErrForbidden
		}
		title = strings.TrimSpace(title)
		if !organization.ValidID(id) {
			return ErrNotFound
		}
		if !validTitle(title) {
			return ErrInvalid
		}
		copy, err := d.Get(ctx, id)
		if err != nil {
			return err
		}
		if snapshot != nil {
			if !validSource(snapshot.Source) {
				return ErrInvalid
			}
			copy.Graph, copy.Editor = []byte("{}"), []byte("{}")
			copy.setSource(snapshot.Source)
			if snapshot.Edit.Variables == nil {
				return ErrInvalid
			}
			if snapshot.Edit.Texts == nil && snapshot.Edit.Mode == "" && len(snapshot.Edit.Results) == 0 {
				if err := copy.setVariables(snapshot.Edit.Variables); err != nil {
					return err
				}
			} else if err := copy.apply(snapshot.Edit); err != nil {
				return err
			}
		}
		copy.AgentCount = 0
		copy.ID, copy.Title = "", title
		copy.Version, copy.Published, copy.Archived, copy.Changed = 0, nil, false, false
		out, err = d.CreateWithAudit(ctx, copy)
		return err
	})
	return out, err
}

type List struct {
	Scenarios []Summary
	CanCreate bool
}

func (s Service) List(ctx context.Context, token, org string, archived bool) (List, error) {
	var out List
	err := s.Repository.WithOrganization(ctx, token, org, false, func(role roles.Role, d Drafts) error {
		if archived && !role.Allows(roles.EditAgentsAndScenarios) {
			return identity.ErrForbidden
		}
		if !role.Allows(roles.ViewDrafts) {
			var err error
			out.Scenarios, err = d.ListPublished(ctx)
			return err
		}
		out.CanCreate = role.Allows(roles.EditAgentsAndScenarios)
		var err error
		out.Scenarios, err = d.List(ctx, archived)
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
		if out.Archived && !role.Allows(roles.EditAgentsAndScenarios) {
			return ErrNotFound
		}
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
	Mode             string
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
		if !validTitle(title) || e.ExpectedRevision < 1 {
			return ErrInvalid
		}
		current, err := d.Get(ctx, e.ID)
		if err != nil {
			return err
		}
		if current.Archived {
			return ErrState
		}
		if current.Revision != e.ExpectedRevision {
			return ErrConflict
		}
		if err := current.apply(e); err != nil {
			return err
		}
		current.Title = title
		out, err = d.Update(ctx, current)
		return err
	})
	return out, err
}

func (current *Draft) setVariables(variables []dialogue.Variable) error {
	if variables != nil {
		if len(variables) > dialogue.MaxVariables || slices.ContainsFunc(variables, dialogue.Variable.ContainsNull) {
			return ErrInvalid
		}
		current.Variables = variables
	}
	return nil
}

func (current *Draft) apply(e Edit) error {
	if strings.ContainsRune(e.Mode, 0) || (e.Texts != nil && e.Texts.ContainsNull()) {
		return ErrInvalid
	}
	if err := current.setVariables(e.Variables); err != nil {
		return err
	}
	if form, ok := current.Form(); ok {
		if e.Texts == nil {
			return ErrInvalid
		}
		for id, result := range e.Results {
			node := form.Nodes[id]
			if node == nil || node.Type != "finish" || strings.ContainsRune(result.Code, 0) || strings.ContainsRune(result.Name, 0) {
				return ErrInvalid
			}
			node.Result = &result
		}
		if e.Mode != "" {
			form.Mode = e.Mode
		}
		form.SetTexts(*e.Texts)
		var err error
		if current.Graph, err = json.Marshal(form); err != nil {
			return err
		}
	} else if e.Mode != "" || e.Texts != nil || len(e.Results) > 0 {
		// The form cannot describe this graph. Only JSON edits it.
		return ErrInvalid
	}
	return nil
}

type SourceEdit struct {
	ID               string
	ExpectedRevision int32
	Source           string
	Confirm          bool
	Title            *string
	Variables        []dialogue.Variable
}

// SaveSource stores the editor text. A text that is not a usable graph is kept
// as it is. A structure change that ends form editing needs confirmation first.
func (s Service) SaveSource(ctx context.Context, token, org string, e SourceEdit) (Draft, bool, error) {
	var out Draft
	var confirm bool
	err := s.Repository.WithOrganization(ctx, token, org, true, func(role roles.Role, d Drafts) error {
		if !role.Allows(roles.EditAgentsAndScenarios) {
			return identity.ErrForbidden
		}
		if !organization.ValidID(e.ID) {
			return ErrNotFound
		}
		if e.ExpectedRevision < 1 || !validSource(e.Source) {
			return ErrInvalid
		}
		current, err := d.Get(ctx, e.ID)
		if err != nil {
			return err
		}
		if current.Archived {
			return ErrState
		}
		if current.Revision != e.ExpectedRevision {
			return ErrConflict
		}
		if e.Title != nil {
			current.Title = strings.TrimSpace(*e.Title)
			if !validTitle(current.Title) {
				return ErrInvalid
			}
		}
		if err := current.setVariables(e.Variables); err != nil {
			return err
		}
		_, wasForm := domain.Form(current.Graph)
		current.setSource(e.Source)
		if _, nowForm := current.Form(); wasForm && !nowForm && current.Source == nil && !e.Confirm {
			confirm = true
			return nil
		}
		out, err = d.Update(ctx, current)
		return err
	})
	return out, confirm, err
}

type Preview struct {
	Warnings []dialogue.Problem
	Replies  map[string]string
	Problem  *dialogue.Problem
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
	if draft.Archived {
		return Preview{}, ErrState
	}
	if draft.Revision != input.ExpectedRevision {
		return Preview{}, ErrConflict
	}
	template, _, problem := draft.Validate()
	if problem != nil {
		return Preview{Problem: problem}, nil
	}
	if input.AgentID == "" {
		agentName = "Алиса"
	}
	scenario, problem := template.Prepare(draft.Variables, input.Values, dialogue.SystemValues{Agent: agentName, Organization: draft.OrganizationName})
	if problem != nil {
		return Preview{Problem: problem}, nil
	}
	replies, warnings := scenario.Replies()
	if _, ok := draft.Form(); ok {
		domain.FormatOrderReplies(replies)
	}
	return Preview{Replies: replies, Warnings: warnings}, nil
}

// Validate checks the current revision, never the last parsable graph behind
// unfinished source. Only a non-nil template can be prepared for execution.
func (d Draft) Validate() (*dialogue.Template, []dialogue.Problem, *dialogue.Problem) {
	if d.Source != nil {
		_, _, err := domain.Split(*d.Source)
		if p, ok := errors.AsType[*dialogue.Problem](err); ok {
			return nil, nil, p
		}
		return nil, nil, dialogue.JSONProblem(err)
	}
	t, warnings, p := dialogue.CompileDraft(d.Graph, d.Variables)
	if p != nil {
		return nil, nil, p
	}
	// There is no recorded simulation for draft revisions yet.
	return t, append(warnings, dialogue.Problem{Field: "revision", Message: "После изменений сценарий не проверяли в симуляции"}), nil
}

// WithOrganization serializes both decisions with saves and publication.
func (s Service) SetArchived(ctx context.Context, token, org, id string, archived bool) error {
	return s.Repository.WithOrganization(ctx, token, org, true, func(role roles.Role, d Drafts) error {
		if !role.Allows(roles.EditAgentsAndScenarios) {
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
	return s.Repository.WithOrganization(ctx, token, org, true, func(role roles.Role, d Drafts) error {
		if !role.Allows(roles.EditAgentsAndScenarios) {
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
