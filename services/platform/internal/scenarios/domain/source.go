package domain

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"io"
	"maps"
	"reflect"
	"strconv"
	"strings"

	"github.com/AntonUpro/voice-ai-platform/internal/dialogue"
)

// MaxSource bounds the editor text. 256 nodes of 8192 bytes do not fit, but the
// limit keeps a single draft readable in the editor.
const MaxSource = 1 << 20

// Split separates editor metadata from the graph given to the strict validator.
// The text must be one JSON object without duplicate names or NUL characters.
func Split(text string) (graph, editor []byte, err error) {
	var members map[string]jsontext.Value
	if err := json.Unmarshal([]byte(text), &members); err != nil {
		return nil, nil, err
	}
	if members == nil {
		return nil, nil, errors.New("expected a JSON object")
	}
	if err := checkStorage(text); err != nil {
		return nil, nil, err
	}
	if meta, ok := members["editor"]; ok {
		if meta.Kind() != '{' {
			return nil, nil, &dialogue.Problem{Field: "editor", Message: "Метаданные должны быть объектом JSON"}
		}
		editor = []byte(meta)
		delete(members, "editor")
	}
	graph, err = json.Marshal(members, json.Deterministic(true))
	return graph, editor, err
}

// PostgreSQL jsonb rejects escaped NUL even in metadata and keys.
func checkStorage(text string) error {
	dec := jsontext.NewDecoder(strings.NewReader(text))
	for {
		token, err := dec.ReadToken()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		if token.Kind() == '0' {
			if _, err := strconv.ParseFloat(token.String(), 64); err != nil {
				return &dialogue.Problem{Field: "JSON" + string(dec.StackPointer()), Message: "Число вне допустимого диапазона"}
			}
		}
		if token.Kind() == '"' && strings.ContainsRune(token.String(), 0) {
			return &dialogue.Problem{Field: "JSON" + string(dec.StackPointer()), Message: "Недопустимый нулевой байт в JSON"}
		}
	}
}

// Text renders the editor view: the graph with its metadata under "editor".
// The order of keys is canonical.
func Text(graph, editor []byte) (string, error) {
	var members map[string]jsontext.Value
	if err := json.Unmarshal(graph, &members); err != nil {
		return "", err
	}
	if len(editor) > 0 && string(editor) != "{}" {
		members["editor"] = jsontext.Value(editor)
	}
	out, err := json.Marshal(members, json.Deterministic(true))
	if err != nil {
		return "", err
	}
	// jsonb reorders keys, so sort nested ones too. The same graph then always
	// gives the same text, whichever way it was read.
	value := jsontext.Value(out)
	if err := value.Canonicalize(); err != nil {
		return "", err
	}
	if err := value.Indent(jsontext.WithIndent("  ")); err != nil {
		return "", err
	}
	// Do not let display indentation make a valid draft too large to copy.
	if len(value) > MaxSource {
		if err := value.Compact(); err != nil {
			return "", err
		}
	}
	return string(value), nil
}

// Form parses a graph that the order form can edit without loss: the same steps
// and transitions as the template, and no member the form does not know.
func Form(graph []byte) (Graph, bool) {
	var g Graph
	if json.Unmarshal(graph, &g, json.RejectUnknownMembers(true)) != nil {
		return g, false
	}
	back, err := json.Marshal(g)
	if err != nil || !sameJSON(graph, back) {
		return g, false
	}
	order := Order()
	if g.Start != order.Start || len(g.Nodes) != len(order.Nodes) {
		return g, false
	}
	for id, want := range order.Nodes {
		n := g.Nodes[id]
		if n == nil || n.Type != want.Type || n.Next != want.Next || !maps.Equal(n.Transitions, want.Transitions) {
			return g, false
		}
	}
	return g, true
}

func sameJSON(a, b []byte) bool {
	var x, y any
	return json.Unmarshal(a, &x) == nil && json.Unmarshal(b, &y) == nil && reflect.DeepEqual(x, y)
}

// Minimal is the working example for a scenario created without a template.
func Minimal() []byte {
	return []byte(`{
  "mode": "scripted",
  "start_node": "greeting",
  "nodes": {
    "greeting": {"type": "message", "text": "Здравствуйте!", "next": "question"},
    "question": {"type": "question", "text": "Вам удобно говорить?", "transitions": {
      "yes": "finish", "no": "finish", "unknown": "finish"}},
    "finish": {"type": "finish", "text": "Спасибо, до свидания!",
      "result": {"code": "completed", "name": "Разговор завершён"}}
  }
}`)
}
