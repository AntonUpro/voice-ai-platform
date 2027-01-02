package application

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"github.com/AntonUpro/voice-ai-platform/internal/dialogue"
	"github.com/AntonUpro/voice-ai-platform/internal/organization"
	"github.com/AntonUpro/voice-ai-platform/internal/transcript"
	identity "github.com/AntonUpro/voice-ai-platform/services/platform/internal/identity/application"
	roles "github.com/AntonUpro/voice-ai-platform/services/platform/internal/identity/domain"
)

// TestAgentName stands in for the agent when only scenario logic is tested.
const TestAgentName = "Алиса"

// NoResponse ends a test when the current question has no silence branch,
// like ErrSilence ends a voice session.
const NoResponse dialogue.Outcome = "no_response"

// SimulationSnapshot fixes settings and test data at start, so later saves and
// publications never change an open test.
type SimulationSnapshot struct {
	Graph     json.RawMessage
	Variables []dialogue.Variable
	Values    map[string]string
	System    dialogue.SystemValues
	// Drafts marks a test that needs draft access on every request.
	Drafts bool
}

type Simulation struct {
	Snapshot SimulationSnapshot
	Position dialogue.Position
}

// Simulations are visible only to their initiator in the current organization.
type Simulations interface {
	CreateSimulation(context.Context, SimulationSnapshot, dialogue.Position) (string, error)
	// LockSimulation serializes events of one test until the transaction ends.
	LockSimulation(context.Context, string) (Simulation, error)
	SaveSimulation(context.Context, string, dialogue.Position) error
	DeleteSimulation(context.Context, string) error
}

// SimulationState is the reply after an event. ID is empty once the test has
// ended and its state is gone.
type SimulationState struct {
	ID, Text        string
	Outcome, Intent string
	Result          *dialogue.Result
}

// SimulationEvent kinds: text, repeat and silence.
type SimulationEvent struct{ Kind, Text string }

func (s Service) StartSimulation(ctx context.Context, token, org string, q Selection, values map[string]string) (SimulationState, *dialogue.Problem, error) {
	var out SimulationState
	var problem *dialogue.Problem
	if len(values) > dialogue.MaxVariables {
		return out, nil, ErrInvalid
	}
	for _, v := range values {
		if !transcript.ValidText(v) {
			return out, nil, ErrInvalid
		}
	}
	err := s.Repository.WithOrganization(ctx, token, org, false, func(role roles.Role, d Drafts) error {
		launch, err := s.prepare(ctx, org, role, d, q)
		if err != nil {
			return err
		}
		if launch.Scenario.Mode != "scripted" {
			return Incompatibility("Проверка Hybrid в чате пока недоступна. Выберите сценарий Scripted")
		}
		snapshot := SimulationSnapshot{
			Graph: launch.Scenario.Graph, Variables: launch.Scenario.Variables, Values: map[string]string{},
			System: dialogue.SystemValues{Agent: launch.Agent.Name, Organization: launch.OrganizationName},
			Drafts: q.Drafts(),
		}
		if q.AgentID == "" {
			snapshot.System.Agent = TestAgentName
		}
		for _, v := range snapshot.Variables {
			if value, ok := values[v.Name]; ok {
				snapshot.Values[v.Name] = value
			}
		}
		var scenario *dialogue.Scenario
		if scenario, problem = snapshot.prepare(); problem != nil {
			return nil
		}
		step := scenario.Start()
		out = state(step)
		if !step.Done() {
			out.ID, err = d.CreateSimulation(ctx, snapshot, step.Position())
		}
		return err
	})
	if err != nil || problem != nil {
		return SimulationState{}, problem, err
	}
	return out, nil, nil
}

func (s Service) SendSimulationEvent(ctx context.Context, token, org, id string, e SimulationEvent) (SimulationState, error) {
	switch {
	case e.Kind == "text" && (!transcript.ValidText(e.Text) || strings.TrimSpace(e.Text) == ""):
		return SimulationState{}, ErrInvalid
	case e.Kind != "text" && e.Kind != "repeat" && e.Kind != "silence":
		return SimulationState{}, ErrInvalid
	}
	var out SimulationState
	err := s.Repository.WithOrganization(ctx, token, org, false, func(role roles.Role, d Drafts) error {
		if !role.Allows(roles.SimulateText) {
			return identity.ErrForbidden
		}
		if !organization.ValidID(id) {
			return ErrNotFound
		}
		current, err := d.LockSimulation(ctx, id)
		if err != nil {
			return err
		}
		if current.Snapshot.Drafts && !role.Allows(roles.ViewDrafts) {
			return identity.ErrForbidden
		}
		scenario, problem := current.Snapshot.prepare()
		if problem != nil {
			return problem // The snapshot passed the same check at start.
		}
		step := scenario.Resume(current.Position)
		switch e.Kind {
		case "text":
			step = step.Next(e.Text)
		case "repeat":
			step = step.Advance(dialogue.Repeat)
		case "silence":
			next, ok := step.Silence()
			if !ok {
				out = SimulationState{Outcome: string(NoResponse), Intent: string(dialogue.Unknown)}
				return d.DeleteSimulation(ctx, id)
			}
			step = next
		}
		out = state(step)
		if step.Done() {
			return d.DeleteSimulation(ctx, id)
		}
		out.ID = id
		return d.SaveSimulation(ctx, id, step.Position())
	})
	if err != nil {
		if _, ok := errors.AsType[*dialogue.Problem](err); ok {
			err = errors.New("simulation snapshot no longer prepares")
		}
		return SimulationState{}, err
	}
	return out, nil
}

// StopSimulation removes the state. Only the initiator can find it.
func (s Service) StopSimulation(ctx context.Context, token, org, id string) error {
	return s.Repository.WithOrganization(ctx, token, org, false, func(role roles.Role, d Drafts) error {
		if !role.Allows(roles.SimulateText) {
			return identity.ErrForbidden
		}
		if !organization.ValidID(id) {
			return ErrNotFound
		}
		return d.DeleteSimulation(ctx, id)
	})
}

// prepare compiles without the draft gate, because published versions may
// predate business results, and binds the stored values again.
func (s SimulationSnapshot) prepare() (*dialogue.Scenario, *dialogue.Problem) {
	t, err := dialogue.Compile(s.Graph)
	if err != nil {
		if p, ok := errors.AsType[*dialogue.Problem](err); ok {
			return nil, p
		}
		return nil, dialogue.JSONProblem(err)
	}
	return t.Prepare(s.Variables, s.Values, s.System)
}

func state(step dialogue.Step) SimulationState {
	return SimulationState{Text: step.Text, Outcome: string(step.Outcome), Intent: string(step.Intent), Result: step.Result}
}
