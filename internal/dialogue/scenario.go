// Package dialogue runs deterministic scenarios without I/O.
package dialogue

import (
	_ "embed"
	"strings"
)

type Intent string

const (
	Yes     Intent = "yes"
	No      Intent = "no"
	Unknown Intent = "unknown"
	silence Intent = "silence"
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
	Text                  string
	Intent                Intent
	scenario              *Scenario
	id                    string
	steps, clarifications int
}

func Start() Step { return order.Start() }

func (g *Scenario) Start() Step {
	return Step{scenario: g}.enter(g.g.Start, Unknown)
}

func (s Step) NodeID() string { return s.id }
func (s Step) Done() bool     { return s.Intent != "" }
func (s Step) Hybrid() bool   { return s.scenario.g.Mode == "hybrid" }

func Parse(text string) Intent {
	switch strings.ToLower(strings.Trim(strings.TrimSpace(text), ".!?")) {
	case "да":
		return Yes
	case "нет":
		return No
	default:
		return Unknown
	}
}

func (s Step) Next(text string) Step { return s.Advance(Parse(text)) }

func (s Step) Advance(intent Intent) Step {
	if s.Done() {
		return s
	}
	if intent != Yes && intent != No {
		intent = Unknown
	}
	return s.enter(s.scenario.g.Nodes[s.id].Transitions[intent], intent)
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
		parts = append(parts, n.Text)
		if n.Type == "message" {
			id = n.Next
			continue
		}
		if n.Type == "finish" {
			s.Intent = intent
		} else if s.id != "" && intent == Unknown {
			s.clarifications++
			if s.clarifications > g.MaxClarifications {
				break
			}
		} else {
			s.clarifications = 0
		}
		s.id = id
		s.Text = strings.Join(parts, " ")
		return s
	}
	s.id = "" // Limit fallback is outside the configured graph.
	s.Text = "Не удалось уточнить ответ."
	s.Intent = Unknown
	return s
}
