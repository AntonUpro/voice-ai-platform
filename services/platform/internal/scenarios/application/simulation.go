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

const (
	sourceStart       = "start"
	sourceRule        = "rule"
	sourceModel       = "model"
	sourceModelFailed = "model_failed"
	sourceRepeat      = "repeat"
	sourceSilence     = "silence"

	issueModelFailed       = "model_failed"
	issueNoResponse        = "no_response"
	issueMaxClarifications = "max_clarifications"
	issueMaxSteps          = "max_steps"
)

var issueMessages = map[string]string{
	issueModelFailed:       "Сбой классификации модели. Намерение обработано как неопределённое.",
	issueNoResponse:        "Абонент не ответил, перехода на молчание нет.",
	issueMaxClarifications: "Исчерпан предел уточнений.",
	issueMaxSteps:          "Превышен лимит шагов.",
}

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

const SimulationIdleTimeout = 30 * time.Minute

type Simulation struct {
	UpdatedAt time.Time
	Snapshot  SimulationSnapshot
	Progress  Progress
}

// Progress embeds the original position so sessions created before event IDs
// were introduced still resume from the same node.
type Progress struct {
	dialogue.Position
	Number   uint32
	Finished bool
	Events   map[string]Receipt
	// Before the first event and for legacy clients there is no receipt.
	LastText     string `json:",omitempty"`
	LastIntent   string `json:",omitempty"`
	Pending, Key string
	Deadline     time.Time
	Trace        []SimulationTrace
}

// SimulationTrace is one step of the diagnostic path. Duration is stored in
// nanoseconds so total handling time does not lose short events.
type SimulationTrace struct {
	Position uint32               `json:"position,omitempty"`
	From     string               `json:"from,omitempty"`
	Step     string               `json:"step,omitempty"`
	Outcome  string               `json:"outcome,omitempty"`
	Intent   string               `json:"intent,omitempty"`
	Source   string               `json:"source,omitempty"`
	Errors   []string             `json:"errors,omitempty"`
	Duration int64                `json:"duration,omitempty"`
	Next     []SimulationNextStep `json:"next,omitempty"`
}

type SimulationNextStep struct {
	Intent string `json:"intent,omitempty"`
	Step   string `json:"step,omitempty"`
}

// SimulationDebugPathStep is one displayed transition. Step is empty when the
// dialogue stopped outside the graph because of a limit.
type SimulationDebugPathStep struct {
	Position       uint32
	From, Step     string
	Outcome        string
	Intent, Source string
	Errors         []string
	DurationMs     uint32
}

type SimulationDebugVariable struct {
	Name, Value string
}

type SimulationDebugIssue struct {
	Position uint32
	Code     string
	Message  string
}

// SimulationDebug explains decisions without exposing model instructions or
// raw classifier errors. It is only attached for roles with draft access.
type SimulationDebug struct {
	Path        []SimulationDebugPathStep
	CurrentStep string
	NextSteps   []SimulationNextStep
	Intent      string
	Source      string
	Variables   []SimulationDebugVariable
	Errors      []SimulationDebugIssue
	DurationMs  uint32
}

type Receipt struct {
	Key   string
	State SimulationState
}

// Simulations are visible only to their initiator in the current organization.
type Simulations interface {
	CreateSimulation(context.Context, Simulation) (string, error)
	// LockSimulation serializes events of one test until the transaction ends.
	LockSimulation(context.Context, string) (Simulation, error)
	SaveSimulation(context.Context, string, Progress, time.Time) error
	ReserveClassification(context.Context, string) (string, error)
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
	Debug           *SimulationDebug
}

// SimulationEvent kinds: text, repeat and silence.
type SimulationEvent struct {
	ID, Kind, Text string
	Position       uint32
}

func (s Service) StartSimulation(ctx context.Context, token, org string, q Selection, values map[string]string) (SimulationState, *dialogue.Problem, error) {
	started := s.now()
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
	err := s.Repository.WithOrganization(ctx, token, org, true, func(role roles.Role, d Drafts) error {
		launch, err := s.prepare(ctx, org, role, d, q)
		if err != nil {
			return err
		}
		viewDebug := role.Allows(roles.ViewDrafts)
		synthetic := !viewDebug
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
		progress := Progress{Position: step.Position(), LastText: out.Text, LastIntent: out.Intent}
		if viewDebug {
			progress.Trace = []SimulationTrace{{
				Step: step.NodeID(), Outcome: string(step.Outcome), Source: sourceStart,
				Errors: outcomeErrors(step.Outcome), Duration: elapsed(s.now().Sub(started)),
				Next: nextSteps(step),
			}}
			out.Debug = debugState(snapshot, progress)
		}
		if !step.Done() {
			out.ID, err = d.CreateSimulation(ctx, Simulation{Snapshot: snapshot, Progress: progress, UpdatedAt: s.now()})
		}
		return err
	})
	if err != nil || problem != nil {
		return SimulationState{}, problem, err
	}
	return out, nil, nil
}

func (s Service) SendSimulationEvent(ctx context.Context, token, org, id string, e SimulationEvent) (SimulationState, error) {
	started := s.now()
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
		viewDebug := false
		err := s.Repository.WithOrganization(ctx, token, org, true, func(role roles.Role, d Drafts) error {
			current, err := s.lockSimulation(ctx, role, d, id)
			if err != nil {
				return err
			}
			snap, p := current.Snapshot, current.Progress
			viewDebug = role.Allows(roles.ViewDrafts)
			conflict := func() error {
				out = current.latest(id)
				return ErrEventConflict
			}
			if receipt, ok := p.Events[e.ID]; ok {
				if receipt.Key != key {
					return conflict()
				}
				out = receipt.State
				return nil
			}

			if e.ID == "" && (snap.Model != "" || p.Events != nil || e.Position != 0) {
				return ErrInvalid
			}
			if p.Finished || (e.ID != "" && p.Number != e.Position) {
				return conflict()
			}
			scenario, problem := snap.prepare()
			if problem != nil {
				return errors.New("simulation snapshot no longer prepares")
			}
			step := scenario.Resume(p.Position)
			intent := dialogue.Parse(e.Text)
			display, source := string(intent), sourceRule
			if e.Kind == "repeat" {
				intent, display, source = dialogue.Repeat, string(dialogue.Repeat), sourceRepeat
				if !step.Question().Allows(dialogue.Repeat) {
					// Without a repeat branch the dialogue treats it as unclear.
					display, source = string(dialogue.Unknown), sourceRule
				}
			} else if e.Kind == "silence" {
				display, source = sourceSilence, sourceSilence
			}
			failed := false
			if e.Kind == "text" && intent == dialogue.Unknown && snap.Model != "" {
				switch {
				case p.Pending == "":
					reservation, err := d.ReserveClassification(ctx, snap.Model)
					if err != nil {
						return err
					}
					p.Pending = e.ID
					p.Key = key
					p.Deadline = s.now().Add(time.Minute)
					request = &classification{reservation: reservation, model: snap.Model, instructions: snap.Instructions, question: step.Question()}
					return d.SaveSimulation(ctx, id, p, s.now())
				case p.Pending != e.ID || p.Key != key:
					return conflict()
				case answer == nil && s.now().Before(p.Deadline):
					wait = true
					return nil
				case answer == nil:
					// A worker disappeared. Never submit the same request twice.
					answer = &classification{intent: dialogue.Unknown, failed: true}
				}
				intent, display = answer.intent, string(answer.intent)
				failed = answer.failed
				source = sourceModel
				if failed {
					source = sourceModelFailed
				}
				p.Pending, p.Key, p.Deadline = "", "", time.Time{}
			} else if p.Pending != "" {
				return conflict()
			}
			now := s.now()
			out, err = p.advance(ctx, d, id, e, key, step, snap, simulationDecision{
				intent: intent, display: display, source: source, failed: failed,
				duration: elapsed(now.Sub(started)), at: now,
			}, viewDebug)
			return err
		})
		if !viewDebug {
			out.Debug = nil
		}
		if errors.Is(err, ErrEventConflict) {
			return out, err
		}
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
			// Charge actual usage even if the simulation was stopped or access revoked during inference.
			if err := s.Repository.FinishClassification(ctx, org, answer.reservation, answer.tokens); err != nil {
				return SimulationState{}, err
			}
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

type simulationDecision struct {
	at              time.Time
	intent          dialogue.Intent
	display, source string
	failed          bool
	duration        int64
}

// advance commits the graph transition and its receipt together.
func (p Progress) advance(ctx context.Context, d Simulations, id string, e SimulationEvent, key string, step dialogue.Step, snap SimulationSnapshot, decision simulationDecision, debug bool) (SimulationState, error) {
	before := step.NodeID()
	switch e.Kind {
	case "text":
		step = step.Advance(decision.intent)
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
		out.Intent = string(decision.intent)
	}
	p.Number++
	out.Position = p.Number
	out.ModelFailed = decision.failed
	p.Finished = step.Done()
	if debug {
		// Sessions created before diagnostics existed get a start entry.
		if len(p.Trace) == 0 {
			p.Trace = append(p.Trace, SimulationTrace{Step: before, Source: sourceStart})
		}
		// Only the last entry needs the branches of its resulting step.
		p.Trace[len(p.Trace)-1].Next = nil
		issues := outcomeErrors(step.Outcome)
		if decision.failed {
			issues = append([]string{issueModelFailed}, issues...)
		}
		p.Trace = append(p.Trace, SimulationTrace{
			Position: p.Number, From: before, Step: step.NodeID(), Outcome: string(step.Outcome),
			Intent: decision.display, Source: decision.source, Errors: issues,
			Duration: decision.duration, Next: nextSteps(step),
		})
		out.Debug = debugState(snap, p)
	}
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
		p.LastText, p.LastIntent = "", ""
	} else {
		p.LastText, p.LastIntent = out.Text, out.Intent
	}
	return out, d.SaveSimulation(ctx, id, p, decision.at)
}

type classification struct {
	reservation         string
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

func (s Service) lockSimulation(ctx context.Context, role roles.Role, d Simulations, id string) (Simulation, error) {
	if !role.Allows(roles.SimulateText) {
		return Simulation{}, identity.ErrForbidden
	}
	if !organization.ValidID(id) {
		return Simulation{}, ErrNotFound
	}
	current, err := d.LockSimulation(ctx, id)
	if err != nil {
		return Simulation{}, err
	}
	if !s.now().Before(current.UpdatedAt.Add(SimulationIdleTimeout)) {
		return Simulation{}, ErrNotFound
	}
	snap := current.Snapshot
	if !role.Allows(roles.ViewDrafts) && (snap.Drafts || !snap.Synthetic) {
		return Simulation{}, identity.ErrForbidden
	}
	return current, nil
}

// A pending first classification has no receipt yet.
func (s Simulation) latest(id string) SimulationState {
	for _, r := range s.Progress.Events {
		if r.State.Position == s.Progress.Number {
			return r.State
		}
	}
	out := SimulationState{Text: s.Progress.LastText, Intent: s.Progress.LastIntent}
	// Older rows did not retain the opening line.
	if s.Progress.Number == 0 && out.Text == "" {
		if scenario, problem := s.Snapshot.prepare(); problem == nil {
			out = state(scenario.Start())
		}
	}
	out.ID, out.Position = id, s.Progress.Number
	if len(s.Progress.Trace) > 0 {
		out.Debug = debugState(s.Snapshot, s.Progress)
	}
	return out
}

// StopSimulation removes the state. Only the initiator can find it.
func (s Service) StopSimulation(ctx context.Context, token, org, id string) error {
	return s.Repository.WithOrganization(ctx, token, org, false, func(role roles.Role, d Drafts) error {
		if _, err := s.lockSimulation(ctx, role, d, id); err != nil {
			return err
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

func elapsed(d time.Duration) int64 {
	if d < 0 {
		return 0
	}
	return int64(d)
}

func durationMs(ns int64) uint32 {
	if ns <= 0 {
		return 0
	}
	ms := (ns + int64(time.Millisecond) - 1) / int64(time.Millisecond)
	if ms > 1<<32-1 {
		return 1<<32 - 1
	}
	return uint32(ms)
}

func nextSteps(step dialogue.Step) []SimulationNextStep {
	var out []SimulationNextStep
	for _, next := range step.NextSteps() {
		out = append(out, SimulationNextStep{Intent: string(next.Intent), Step: next.Step})
	}
	return out
}

func outcomeErrors(outcome dialogue.Outcome) []string {
	switch outcome {
	case dialogue.MaxStepsReached:
		return []string{issueMaxSteps}
	case dialogue.MaxClarificationsReached:
		return []string{issueMaxClarifications}
	case NoResponse:
		return []string{issueNoResponse}
	default:
		return nil
	}
}

func issueMessage(code string) string {
	if message, ok := issueMessages[code]; ok {
		return message
	}
	return "Ошибка обработки шага."
}

// debugState includes only declared test variables and fixed issue texts.
// Model instructions and raw classifier errors never enter diagnostics.
func debugState(snap SimulationSnapshot, p Progress) *SimulationDebug {
	d := &SimulationDebug{}
	var total int64
	for _, trace := range p.Trace {
		total += trace.Duration
		step := SimulationDebugPathStep{
			Position: trace.Position, From: trace.From, Step: trace.Step, Outcome: trace.Outcome,
			Intent: trace.Intent, Source: trace.Source, DurationMs: durationMs(trace.Duration),
		}
		if len(trace.Errors) > 0 {
			step.Errors = append([]string(nil), trace.Errors...)
		}
		d.Path = append(d.Path, step)
		for _, code := range trace.Errors {
			d.Errors = append(d.Errors, SimulationDebugIssue{
				Position: trace.Position, Code: code, Message: issueMessage(code),
			})
		}
	}
	if n := len(p.Trace); n > 0 {
		last := p.Trace[n-1]
		d.CurrentStep, d.Intent, d.Source = last.Step, last.Intent, last.Source
		if len(last.Next) > 0 {
			d.NextSteps = append([]SimulationNextStep(nil), last.Next...)
		}
	}
	d.DurationMs = durationMs(total)
	for _, variable := range snap.Variables {
		value := snap.Values[variable.Name]
		if strings.TrimSpace(value) == "" {
			value = variable.DefaultValue
		}
		d.Variables = append(d.Variables, SimulationDebugVariable{Name: variable.Name, Value: value})
	}
	return d
}
