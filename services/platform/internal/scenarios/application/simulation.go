package application

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/AntonUpro/voice-ai-platform/internal/dialogue"
	"github.com/AntonUpro/voice-ai-platform/internal/organization"
	"github.com/AntonUpro/voice-ai-platform/internal/transcript"
	identity "github.com/AntonUpro/voice-ai-platform/services/platform/internal/identity/application"
	roles "github.com/AntonUpro/voice-ai-platform/services/platform/internal/identity/domain"
)

var ErrEventConflict = errors.New("simulation event or position has changed")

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
	Drafts, Synthetic   bool
	Model, Instructions string
}

type Simulation struct {
	Snapshot SimulationSnapshot
	Progress Progress
}

// Progress embeds the original position so sessions created before event IDs
// were introduced still resume from the same node.
type Progress struct {
	dialogue.Position
	Number       uint32
	Finished     bool
	Events       map[string]Receipt
	Pending, Key string
	Deadline     time.Time
}

type Receipt struct {
	Key   string
	State SimulationState
}

// Simulations are visible only to their initiator in the current organization.
type Simulations interface {
	CreateSimulation(context.Context, SimulationSnapshot, dialogue.Position) (string, error)
	// LockSimulation serializes events of one test until the transaction ends.
	LockSimulation(context.Context, string) (Simulation, error)
	SaveSimulation(context.Context, string, Progress) error
	RecordClassification(context.Context, string, int) error
	DeleteSimulation(context.Context, string) error
}

// SimulationState is the reply after an event. ID is empty once the test has
// ended. Accepted event IDs can still be replayed.
type SimulationState struct {
	Position        uint32
	ModelFailed     bool
	ID, Text        string
	Outcome, Intent string
	Result          *dialogue.Result
}

// SimulationEvent kinds: text, repeat and silence.
type SimulationEvent struct {
	ID, Kind, Text string
	Position       uint32
}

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
		synthetic := !role.Allows(roles.ViewDrafts)
		if synthetic && len(values) > 0 {
			return identity.ErrForbidden
		}
		snapshot := SimulationSnapshot{
			Graph: launch.Scenario.Graph, Variables: launch.Scenario.Variables, Values: map[string]string{},
			System: dialogue.SystemValues{Agent: launch.Agent.Name, Organization: launch.OrganizationName},
			Drafts: q.Drafts(), Synthetic: synthetic,
		}
		if q.AgentID == "" {
			snapshot.System.Agent = TestAgentName
		} else if launch.Scenario.Mode == "hybrid" {
			if s.Classify == nil {
				return Incompatibility("Модель классификации недоступна")
			}
			snapshot.Model = launch.Agent.Speech.LLM
			if hint := launch.Agent.ClassificationContext; hint != nil {
				snapshot.Instructions = *hint
			}
		}
		for _, v := range snapshot.Variables {
			if synthetic {
				snapshot.Values[v.Name] = v.Example
			} else if value, ok := values[v.Name]; ok {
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
	case len(e.ID) > 128 || !transcript.ValidText(e.ID):
		return SimulationState{}, ErrInvalid
	case e.Kind == "text" && (!transcript.ValidText(e.Text) || strings.TrimSpace(e.Text) == ""):
		return SimulationState{}, ErrInvalid
	case e.Kind != "text" && e.Kind != "repeat" && e.Kind != "silence":
		return SimulationState{}, ErrInvalid
	}
	// The receipt identifies the request without retaining subscriber text.
	key := fmt.Sprintf("%x", sha256.Sum256(fmt.Appendf(nil, "%d/%s/%s", e.Position, e.Kind, e.Text)))
	var answer *classification
	for {
		var request *classification
		var out SimulationState
		wait := false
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
			snap, p := current.Snapshot, current.Progress
			if !role.Allows(roles.ViewDrafts) && (snap.Drafts || !snap.Synthetic) {
				return identity.ErrForbidden
			}
			if receipt, ok := p.Events[e.ID]; ok {
				if receipt.Key != key {
					return ErrEventConflict
				}
				out = receipt.State
				return nil
			}
			if p.Finished {
				return ErrNotFound
			}
			if e.ID == "" && (snap.Model != "" || p.Events != nil || e.Position != 0) {
				return ErrInvalid
			}
			if e.ID != "" && p.Number != e.Position {
				return ErrEventConflict
			}
			scenario, problem := snap.prepare()
			if problem != nil {
				return errors.New("simulation snapshot no longer prepares")
			}
			step := scenario.Resume(p.Position)
			intent := dialogue.Parse(e.Text)
			if e.Kind == "text" && intent == dialogue.Unknown && snap.Model != "" {
				switch {
				case p.Pending == "":
					p.Pending = e.ID
					p.Key = key
					p.Deadline = time.Now().Add(time.Minute)
					request = &classification{model: snap.Model, instructions: snap.Instructions, question: step.Question()}
					return d.SaveSimulation(ctx, id, p)
				case p.Pending != e.ID || p.Key != key:
					return ErrEventConflict
				case answer == nil && time.Now().Before(p.Deadline):
					wait = true
					return nil
				case answer == nil:
					// A worker disappeared. Never submit the same request twice.
					answer = &classification{intent: dialogue.Unknown, failed: true}
				}
				intent = answer.intent
				if answer.tokens > 0 {
					if err := d.RecordClassification(ctx, snap.Model, answer.tokens); err != nil {
						return err
					}
				}
				p.Pending, p.Key, p.Deadline = "", "", time.Time{}
			} else if p.Pending != "" {
				return ErrEventConflict
			}
			out, err = p.advance(ctx, d, id, e, key, step, intent, answer != nil && answer.failed)
			return err
		})
		if err != nil {
			return SimulationState{}, err
		}
		switch {
		case request != nil:
			// No transaction or connection is held while waiting for inference.
			answer = request
			answer.run(ctx, s, e.Text)
			// A lost HTTP response must not leave the reserved event pending.
			// The final transaction still checks the session and permissions.
			var cancel context.CancelFunc
			ctx, cancel = context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
			defer cancel()
		case wait:
			select {
			case <-ctx.Done():
				return SimulationState{}, ctx.Err()
			case <-time.After(150 * time.Millisecond):
			}
		default:
			return out, nil
		}
	}
}

// advance commits the graph transition and its receipt together with usage.
func (p Progress) advance(ctx context.Context, d Simulations, id string, e SimulationEvent, key string, step dialogue.Step, intent dialogue.Intent, failed bool) (SimulationState, error) {
	switch e.Kind {
	case "text":
		step = step.Advance(intent)
	case "repeat":
		step = step.Advance(dialogue.Repeat)
	case "silence":
		next, ok := step.Silence()
		if !ok {
			step = dialogue.Step{Outcome: NoResponse, Intent: dialogue.Unknown}
		} else {
			step = next
		}
	}
	out := state(step)
	if e.Kind == "text" {
		out.Intent = string(intent)
	}
	p.Number++
	out.Position = p.Number
	out.ModelFailed = failed
	p.Finished = step.Done()
	if !p.Finished {
		out.ID = id
		p.Position = step.Position()
	} else if e.ID == "" {
		return out, d.DeleteSimulation(ctx, id)
	}
	if e.ID != "" {
		if p.Events == nil {
			p.Events = make(map[string]Receipt)
		}
		p.Events[e.ID] = Receipt{Key: key, State: out}
	}
	return out, d.SaveSimulation(ctx, id, p)
}

type classification struct {
	model, instructions string
	question            dialogue.Question
	intent              dialogue.Intent
	tokens              int
	failed              bool
}

func (c *classification) run(ctx context.Context, s Service, text string) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	if s.Classify == nil {
		c.intent, c.failed = dialogue.Unknown, true
		return
	}
	var err error
	c.intent, c.tokens, err = s.Classify(ctx, c.model, c.instructions, c.question, text)
	if err != nil || !c.question.Allows(c.intent) {
		c.intent = dialogue.Unknown
		c.failed = true
	}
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
