package dialogue

import (
	"encoding/json/v2"
	"fmt"
	"regexp"
	"strings"
)

const MaxSteps = 64

type node struct {
	Type        string            `json:"type"`
	Text        string            `json:"text"`
	Next        string            `json:"next"`
	Transitions map[Intent]string `json:"transitions"`
}

type graph struct {
	Start             string          `json:"start_node"`
	Mode              string          `json:"mode"`
	MaxSteps          int             `json:"max_steps"`
	MaxClarifications int             `json:"max_clarifications"`
	Nodes             map[string]node `json:"nodes"`
}

// Scenario contains a validated graph with variables bound for one call.
type Scenario struct{ g graph }

// Load binds literal values once. No model output or variable can select a node.
func Load(data []byte, variables map[string]string) (*Scenario, error) {
	g := graph{Mode: "scripted", MaxSteps: MaxSteps, MaxClarifications: 1}
	if err := json.Unmarshal(data, &g, json.RejectUnknownMembers(true)); err != nil {
		return nil, err
	}
	if g.Mode != "scripted" && g.Mode != "hybrid" {
		return nil, fmt.Errorf("unknown mode %q", g.Mode)
	}
	if g.MaxSteps < 1 || g.MaxSteps > MaxSteps || g.MaxClarifications < 0 || g.MaxClarifications > MaxSteps {
		return nil, fmt.Errorf("expected max_steps in 1..%d and max_clarifications in 0..%d", MaxSteps, MaxSteps)
	}
	if len(g.Nodes) > 256 {
		return nil, fmt.Errorf("too many nodes")
	}
	if _, ok := g.Nodes[g.Start]; !ok {
		return nil, fmt.Errorf("missing start_node %q", g.Start)
	}
	for id, n := range g.Nodes {
		if strings.TrimSpace(id) == "" {
			return nil, fmt.Errorf("empty node ID")
		}
		if err := n.validate(); err != nil {
			return nil, fmt.Errorf("node %q: %w", id, err)
		}
		text, err := render(n.Text, variables)
		if err != nil {
			return nil, fmt.Errorf("node %q: %w", id, err)
		}
		n.Text = text
		g.Nodes[id] = n
	}
	if err := g.validatePaths(); err != nil {
		return nil, err
	}
	return &Scenario{g}, nil
}

func (n node) validate() error {
	switch n.Type {
	case "question":
		if n.Next != "" || n.Transitions[Yes] == "" || n.Transitions[No] == "" || n.Transitions[Unknown] == "" {
			return fmt.Errorf("question requires yes, no and unknown transitions and no next")
		}
		for intent := range n.Transitions {
			switch intent {
			case Yes, No, Unknown, silence:
			default:
				return fmt.Errorf("unsupported transition %q", intent)
			}
		}
	case "message":
		if n.Next == "" || n.Transitions != nil {
			return fmt.Errorf("message requires next only")
		}
	case "finish":
		if n.Next != "" || n.Transitions != nil {
			return fmt.Errorf("finish cannot have outgoing edges")
		}
	default:
		return fmt.Errorf("unsupported node type %q", n.Type)
	}
	return nil
}

// Visit forward from start, then backwards from every finish. Question loops
// are bounded at runtime, but an automatic message loop has no useful exit.
func (g graph) validatePaths() error {
	seen := map[string]bool{}
	parents := map[string][]string{}
	queue := []string{g.Start}
	var ends []string
	for len(queue) > 0 {
		id := queue[0]
		queue = queue[1:]
		if seen[id] {
			continue
		}
		seen[id] = true
		n := g.Nodes[id]
		if n.Type == "finish" {
			ends = append(ends, id)
		}
		var targets []string
		if n.Next != "" {
			targets = append(targets, n.Next)
		}
		for _, to := range n.Transitions {
			targets = append(targets, to)
		}
		for _, to := range targets {
			if _, ok := g.Nodes[to]; !ok {
				return fmt.Errorf("node %q points to missing node %q", id, to)
			}
			parents[to] = append(parents[to], id)
			queue = append(queue, to)
		}
	}
	for id := range g.Nodes {
		if !seen[id] {
			return fmt.Errorf("unreachable node %q", id)
		}
	}
	for len(ends) > 0 {
		id := ends[0]
		ends = ends[1:]
		if seen[id] {
			delete(seen, id)
			ends = append(ends, parents[id]...)
		}
	}
	for id := range seen {
		return fmt.Errorf("no path from %q to finish", id)
	}
	return nil
}

var variableName = regexp.MustCompile(`^[a-zA-Z_][a-zA-Z_0-9]*$`)

func render(text string, vars map[string]string) (string, error) {
	var out strings.Builder
	for {
		before, rest, found := strings.Cut(text, "{{")
		if strings.ContainsAny(before, "{}") {
			return "", fmt.Errorf("invalid placeholder")
		}
		out.WriteString(before)
		if !found {
			break
		}
		name, tail, closed := strings.Cut(rest, "}}")
		if !closed || !variableName.MatchString(name) {
			return "", fmt.Errorf("invalid placeholder")
		}
		value, ok := vars[name]
		if !ok || strings.TrimSpace(value) == "" {
			return "", fmt.Errorf("missing variable %q", name)
		}
		if out.Len()+len(value) > 8192 {
			return "", fmt.Errorf("text too long")
		}
		out.WriteString(value)
		text = tail
	}
	if out.Len() > 8192 || strings.TrimSpace(out.String()) == "" {
		return "", fmt.Errorf("expected nonempty text up to 8192 bytes")
	}
	return out.String(), nil
}
