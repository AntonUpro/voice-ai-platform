package domain

import "strings"

const OrderTemplate = "order-confirmation"

type Texts struct {
	Greeting, Question, Clarification, Agreement, Refusal, Undecided string
}

type Graph struct {
	Mode              string           `json:"mode"`
	Start             string           `json:"start_node"`
	MaxClarifications int              `json:"max_clarifications"`
	Nodes             map[string]*Node `json:"nodes"`
}

type Node struct {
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
	return Graph{Mode: "scripted", Start: "greeting", MaxClarifications: 1, Nodes: map[string]*Node{
		"greeting":      {Type: "message", Text: "Здравствуйте!", Next: "question"},
		"question":      question("Подтверждаете заказ?", "clarification"),
		"clarification": question("Уточните, пожалуйста, да или нет?", "undecided"),
		"agreement":     {Type: "finish", Text: "Спасибо за согласие!"},
		"refusal":       {Type: "finish", Text: "Поняли, спасибо за ответ."},
		"undecided":     {Type: "finish", Text: "Не удалось уточнить ответ. До свидания!"},
	}}
}

func (g Graph) Texts() Texts {
	return Texts{Greeting: g.Nodes["greeting"].Text, Question: g.Nodes["question"].Text,
		Clarification: g.Nodes["clarification"].Text, Agreement: g.Nodes["agreement"].Text,
		Refusal: g.Nodes["refusal"].Text, Undecided: g.Nodes["undecided"].Text}
}

// Only replace text in the stored copy, keeping its original transitions.
func (g Graph) SetTexts(t Texts) {
	g.Nodes["greeting"].Text = t.Greeting
	g.Nodes["question"].Text = t.Question
	g.Nodes["clarification"].Text = t.Clarification
	g.Nodes["agreement"].Text = t.Agreement
	g.Nodes["refusal"].Text = t.Refusal
	g.Nodes["undecided"].Text = t.Undecided
}

func (t Texts) ContainsNull() bool {
	for _, text := range []string{t.Greeting, t.Question, t.Clarification, t.Agreement, t.Refusal, t.Undecided} {
		if strings.ContainsRune(text, 0) {
			return true
		}
	}
	return false
}

func (g Graph) HasOrderFields() bool {
	for _, id := range []string{"greeting", "question", "clarification", "agreement", "refusal", "undecided"} {
		if g.Nodes[id] == nil {
			return false
		}
	}
	return true
}
