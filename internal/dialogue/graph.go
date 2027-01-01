package dialogue

import (
	"cmp"
	"encoding/json/v2"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"

	"github.com/AntonUpro/voice-ai-platform/internal/transcript"
)

const MaxSteps = 64

// A dot distinguishes the prepared reply from any valid variable name.
const replyTextField = "reply.text"

// Result is the business meaning assigned to a finish node by the author.
type Result struct {
	Code string `json:"code"`
	Name string `json:"name"`
}

type node struct {
	Result      *Result `json:"result,omitempty"`
	template    string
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

// Template is a validated graph that can be bound independently for each call.
type Template struct {
	g     graph
	texts map[string][]textPart
}

// Scenario contains a validated graph with variables bound for one call.
type Scenario struct{ g graph }

// IsTerminal checks the node type in this scenario, independent of playback.
func (s *Scenario) IsTerminal(id string) bool { return s.g.Nodes[id].Type == "finish" }

// Result returns an independent copy. Legacy finish nodes have no result.
func (s *Scenario) Result(id string) *Result {
	if r := s.g.Nodes[id].Result; r != nil {
		copy := *r
		return &copy
	}
	return nil
}

// Load binds literal values once. No model output or variable can select a node.
func Load(data []byte, variables map[string]string) (*Scenario, error) {
	t, err := Compile(data)
	if err != nil {
		return nil, err
	}
	return t.Bind(variables)
}

// Compile checks all paths and placeholders without requiring caller data.
func Compile(data []byte) (*Template, error) {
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
	texts := make(map[string][]textPart, len(g.Nodes))
	for _, id := range slices.Sorted(maps.Keys(g.Nodes)) {
		n := g.Nodes[id]
		if strings.TrimSpace(id) == "" || strings.ContainsRune(id, 0) {
			return nil, fmt.Errorf("invalid node ID")
		}
		if r := n.Result; r != nil {
			if n.Type != "finish" {
				return nil, &Problem{Step: id, Field: "result", Message: "Результат допустим только для завершения"}
			}
			if strings.TrimSpace(r.Code) == "" || strings.ContainsRune(r.Code, 0) {
				return nil, &Problem{Step: id, Field: "result.code", Message: "Укажите код результата"}
			}
			if strings.TrimSpace(r.Name) == "" || strings.ContainsRune(r.Name, 0) {
				return nil, &Problem{Step: id, Field: "result.name", Message: "Укажите название результата"}
			}
		}
		if err := n.validate(); err != nil {
			return nil, fmt.Errorf("node %q: %w", id, err)
		}
		parts, err := parseText(n.Text)
		if err != nil {
			return nil, &Problem{Step: id, Field: "text", Message: err.Error()}
		}
		texts[id] = parts
	}
	if err := g.validatePaths(); err != nil {
		return nil, err
	}
	return &Template{g, texts}, nil
}

// Bind renders a fresh set of nodes. Transition maps are read-only.
func (t *Template) Bind(variables map[string]string) (*Scenario, error) {
	scenario, problem := t.bind(variables, false)
	if problem != nil {
		return nil, problem
	}
	return scenario, nil
}

func (t *Template) bind(variables map[string]string, optional bool) (*Scenario, *Problem) {
	g := t.g
	g.Nodes = make(map[string]node, len(t.g.Nodes))
	for _, id := range slices.Sorted(maps.Keys(t.g.Nodes)) {
		n := t.g.Nodes[id]
		text, problem := render(t.texts[id], variables, optional)
		if problem != nil {
			problem.Step = id
			return nil, problem
		}
		n.template = n.Text
		n.Text = text
		g.Nodes[id] = n
	}
	if err := g.validateReplies(); err != nil {
		return nil, err
	}
	return &Scenario{g}, nil
}

// A message has exactly one successor. validatePaths has already ruled out
// message-only cycles, so every chain ends at a question or finish.
func (g graph) validateReplies() *Problem {
	starts := map[string]bool{g.Start: true}
	for _, n := range g.Nodes {
		for _, id := range n.Transitions {
			starts[id] = true
		}
	}
	for _, id := range slices.Sorted(maps.Keys(starts)) {
		size := 0
		for n := g.Nodes[id]; ; n = g.Nodes[n.Next] {
			if n.Text != "" {
				// Step.enter joins nonempty parts with one space.
				if size > 0 {
					size++
				}
				size += len(n.Text)
			}
			if size > transcript.MaxTextBytes {
				return &Problem{Step: id, Field: replyTextField, Message: replyTooLong()}
			}
			if n.Type != "message" {
				break
			}
		}
		if size == 0 {
			return &Problem{Step: id, Field: replyTextField, Message: "После подстановки реплика пуста"}
		}
	}
	return nil
}

func replyTooLong() string {
	return fmt.Sprintf("Реплика превышает %d байта", transcript.MaxTextBytes)
}

func (n node) validate() error {
	switch n.Type {
	case "question":
		if n.Next != "" || n.Transitions[Yes] == "" || n.Transitions[No] == "" || n.Transitions[Unknown] == "" {
			return fmt.Errorf("question requires yes, no and unknown transitions and no next")
		}
		for intent := range n.Transitions {
			switch intent {
			case Yes, No, Unknown, Repeat, silence:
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

type textPart struct {
	literal  string
	variable string
}

func parseText(text string) ([]textPart, error) {
	if strings.TrimSpace(text) == "" || strings.ContainsRune(text, 0) {
		return nil, fmt.Errorf("Укажите непустой текст без нулевого байта")
	}
	var parts []textPart
	for {
		before, rest, found := strings.Cut(text, "{{")
		if strings.ContainsAny(before, "{}") {
			return nil, fmt.Errorf("Проверьте имя переменной и двойные фигурные скобки")
		}
		if !found {
			return append(parts, textPart{literal: before}), nil
		}
		name, tail, closed := strings.Cut(rest, "}}")
		if !closed || !variableName.MatchString(name) {
			return nil, fmt.Errorf("Проверьте имя переменной и двойные фигурные скобки")
		}
		parts = append(parts, textPart{literal: before, variable: name})
		text = tail
	}
}

func render(parts []textPart, vars map[string]string, optional bool) (string, *Problem) {
	var out strings.Builder
	for _, part := range parts {
		value := ""
		if part.variable != "" {
			var exists bool
			value, exists = vars[part.variable]
			if !exists || (!optional && strings.TrimSpace(value) == "") {
				return "", &Problem{Field: part.variable, Message: "Переменная не задана"}
			}
		}
		if out.Len()+len(part.literal)+len(value) > transcript.MaxTextBytes {
			return "", &Problem{Field: cmp.Or(part.variable, replyTextField), Message: replyTooLong()}
		}
		out.WriteString(part.literal)
		out.WriteString(value)
	}
	if !transcript.ValidText(out.String()) {
		return "", &Problem{Field: replyTextField, Message: "Недопустимая или пустая реплика"}
	}
	if strings.TrimSpace(out.String()) == "" {
		return "", nil
	}
	return out.String(), nil
}
