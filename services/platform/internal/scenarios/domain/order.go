package domain

import (
	"strings"

	"github.com/AntonUpro/voice-ai-platform/internal/dialogue"
)

const OrderTemplate = "order-confirmation"

type Texts struct {
	Greeting, Question, Clarification, Agreement, Refusal, Undecided string
}

// Graph mirrors every member of the stored graph so an edit in the form loses
// nothing. Absent optional members stay absent.
type Graph struct {
	Mode              string           `json:"mode,omitempty"`
	Start             string           `json:"start_node"`
	MaxSteps          *int             `json:"max_steps,omitempty"`
	MaxClarifications *int             `json:"max_clarifications,omitempty"`
	Nodes             map[string]*Node `json:"nodes"`
}

type Node struct {
	Result      *dialogue.Result  `json:"result,omitempty"`
	Type        string            `json:"type"`
	Text        string            `json:"text"`
	Next        string            `json:"next,omitempty"`
	Transitions map[string]string `json:"transitions,omitempty"`
}

func Order() Graph {
	question := func(text, fallback string) *Node {
		return &Node{Type: "question", Text: text, Transitions: map[string]string{
			"yes": "agreement", "no": "refusal", "unknown": fallback, "repeat": fallback, "silence": fallback,
		}}
	}
	one := 1
	return Graph{Mode: "scripted", Start: "greeting", MaxClarifications: &one, Nodes: map[string]*Node{
		"greeting":      {Type: "message", Text: "Здравствуйте!", Next: "question"},
		"question":      question("Подтверждаете заказ?", "clarification"),
		"clarification": question("Уточните, пожалуйста, да или нет?", "undecided"),
		"agreement":     {Type: "finish", Result: &dialogue.Result{Code: "customer_agreed", Name: "Согласие абонента"}, Text: "Спасибо за согласие!"},
		"refusal":       {Type: "finish", Result: &dialogue.Result{Code: "order_declined", Name: "Отказ от заказа"}, Text: "Поняли, спасибо за ответ."},
		"undecided":     {Type: "finish", Result: &dialogue.Result{Code: "no_decision", Name: "Нет решения"}, Text: "Не удалось уточнить ответ. До свидания!"},
	}}
}

// fields pairs each form field with its node in the stored order graph.
func (t *Texts) fields() map[string]*string {
	return map[string]*string{
		"greeting": &t.Greeting, "question": &t.Question, "clarification": &t.Clarification,
		"agreement": &t.Agreement, "refusal": &t.Refusal, "undecided": &t.Undecided,
	}
}

func (g Graph) Texts() Texts {
	var t Texts
	for id, field := range t.fields() {
		*field = g.Nodes[id].Text
	}
	return t
}

// Only replace text in the stored copy, keeping its original transitions.
func (g Graph) SetTexts(t Texts) {
	for id, field := range t.fields() {
		g.Nodes[id].Text = *field
	}
}

func (t Texts) ContainsNull() bool {
	for _, text := range t.fields() {
		if strings.ContainsRune(*text, 0) {
			return true
		}
	}
	return false
}

// Use the same joined replies and transitions as the running order scenario.
func OrderReplies(scenario *dialogue.Scenario) map[string]string {
	first := scenario.Start()
	retry := first.Advance(dialogue.Unknown)
	replies := map[string]string{}
	for _, step := range []dialogue.Step{first, retry, first.Advance(dialogue.Yes), first.Advance(dialogue.No), retry.Advance(dialogue.Unknown)} {
		replies[step.NodeID()] = step.Text
	}
	return replies
}
