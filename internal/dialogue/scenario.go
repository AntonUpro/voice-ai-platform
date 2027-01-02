// Package dialogue runs deterministic scenarios without I/O.
package dialogue

import (
	_ "embed"
	"slices"
	"strings"
)

type Intent string

const (
	Yes     Intent = "yes"
	No      Intent = "no"
	Unknown Intent = "unknown"
	Repeat  Intent = "repeat"
	silence Intent = "silence"
)

// Outcome records why the dialogue stopped. It is empty while awaiting input.
type Outcome string

const (
	Finished                 Outcome = "finish"
	MaxStepsReached          Outcome = "max_steps"
	MaxClarificationsReached Outcome = "max_clarifications"
)

//go:embed order.json
var orderJSON []byte

var order = func() *Scenario {
	g, err := Load(orderJSON, nil)
	if err != nil {
		panic(err)
	}
	return g
}()

type Step struct {
	Result                *Result
	Text                  string
	Intent                Intent
	Outcome               Outcome
	scenario              *Scenario
	id                    string
	steps, clarifications int
}

// Order returns the built-in order-v1 scenario for legacy admissions.
func Order() *Scenario { return order }

func Start() Step { return order.Start() }

func (g *Scenario) Start() Step {
	return Step{scenario: g}.enter(g.g.Start, Unknown)
}

// Position is the part of an awaiting step that survives between requests.
type Position struct {
	Node                  string
	Steps, Clarifications int
}

func (s Step) Position() Position { return Position{s.id, s.steps, s.clarifications} }

// Resume continues from a position taken from a step of the same graph.
func (g *Scenario) Resume(p Position) Step {
	return Step{scenario: g, id: p.Node, steps: p.Steps, clarifications: p.Clarifications}
}

func (s Step) NodeID() string { return s.id }
func (s Step) Done() bool     { return s.Outcome != "" }
func (s Step) Hybrid() bool   { return s.scenario.g.Mode == "hybrid" }

// Transition is one configured branch of a question step.
type Transition struct {
	Intent Intent
	Step   string
}

// NextSteps returns the branches of the current question in stable order.
// It is empty for finish and limit steps, so diagnostics never invent an edge.
func (s Step) NextSteps() []Transition {
	if s.Done() {
		return nil
	}
	n, ok := s.scenario.g.Nodes[s.id]
	if !ok || n.Type != "question" {
		return nil
	}
	var out []Transition
	for _, intent := range []Intent{Yes, No, Unknown, Repeat, silence} {
		if to := n.Transitions[intent]; to != "" {
			out = append(out, Transition{Intent: intent, Step: to})
		}
	}
	return out
}

// Question exposes only the unrendered prompt and permitted model outputs.
// A timeout is a session event, never a classifier result.
type Question struct {
	Template string
	repeat   bool
}

func (s Step) Question() Question {
	n := s.scenario.g.Nodes[s.id]
	return Question{Template: n.template, repeat: n.Transitions[Repeat] != ""}
}

func (q Question) Intents() []Intent {
	intents := []Intent{Yes, No, Unknown}
	if q.repeat {
		intents = append(intents, Repeat)
	}
	return intents
}

func (q Question) Allows(intent Intent) bool {
	return slices.Contains(q.Intents(), intent)
}

func Parse(text string) Intent {
	normalized := strings.ToLower(strings.Trim(strings.TrimSpace(text), ".!?"))
	switch strings.Join(strings.Fields(normalized), " ") {
	case "да":
		return Yes
	case "нет":
		return No
	case "повторите", "повторите, пожалуйста", "повторите пожалуйста":
		return Repeat
	default:
		return Unknown
	}
}

func (s Step) Next(text string) Step { return s.Advance(Parse(text)) }

func (s Step) Advance(intent Intent) Step {
	if s.Done() {
		return s
	}
	transitions := s.scenario.g.Nodes[s.id].Transitions
	if intent == Repeat && transitions[Repeat] != "" {
		// A repeat uses the same clarification budget as an ambiguous reply.
		return s.enter(transitions[Repeat], Unknown)
	}
	if intent != Yes && intent != No {
		intent = Unknown
	}
	return s.enter(transitions[intent], intent)
}

// Silence is a timer event. A classifier cannot trigger this edge.
func (s Step) Silence() (Step, bool) {
	if s.Done() {
		return s, false
	}
	to, ok := s.scenario.g.Nodes[s.id].Transitions[silence]
	if !ok {
		return s, false
	}
	return s.enter(to, Unknown), true
}

// Consecutive messages and the following question or finish share one playback.
func (s Step) enter(id string, intent Intent) Step {
	g := s.scenario.g
	var parts []string
	for s.steps < g.MaxSteps {
		s.steps++
		n := g.Nodes[id]
		if n.Text != "" {
			parts = append(parts, n.Text)
		}
		if n.Type == "message" {
			id = n.Next
			continue
		}
		if n.Type == "finish" {
			s.Intent = intent
			s.Outcome = Finished
			s.Result = s.scenario.Result(id)
		} else if s.id != "" && intent == Unknown {
			s.clarifications++
			if s.clarifications > g.MaxClarifications {
				return s.stopAtLimit(MaxClarificationsReached)
			}
		} else {
			s.clarifications = 0
		}
		s.id = id
		s.Text = strings.Join(parts, " ")
		return s
	}
	return s.stopAtLimit(MaxStepsReached)
}

func (s Step) stopAtLimit(reason Outcome) Step {
	s.Outcome = reason
	s.id = "" // Limit fallback is outside the configured graph.
	s.Text = "Не удалось уточнить ответ."
	s.Intent = Unknown
	return s
}
