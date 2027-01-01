package domain_test

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/AntonUpro/voice-ai-platform/internal/dialogue"
	"github.com/AntonUpro/voice-ai-platform/services/platform/internal/scenarios/domain"
)

func orderJSON(t *testing.T) json.RawMessage {
	t.Helper()
	raw, err := json.Marshal(domain.Order())
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func equalJSON(t *testing.T, a, b []byte) {
	t.Helper()
	var x, y any
	if json.Unmarshal(a, &x) != nil || json.Unmarshal(b, &y) != nil || !reflect.DeepEqual(x, y) {
		t.Fatalf("%s != %s", a, b)
	}
}

func TestSplitKeepsEditorMetadataOutOfGraph(t *testing.T) {
	graph, editor, err := domain.Split(`{"start_node":"a","nodes":{},"editor":{"zoom":2}}`)
	if err != nil {
		t.Fatal(err)
	}
	equalJSON(t, graph, []byte(`{"start_node":"a","nodes":{}}`))
	equalJSON(t, editor, []byte(`{"zoom":2}`))
	text, err := domain.Text(graph, editor)
	if err != nil {
		t.Fatal(err)
	}
	again, againEditor, err := domain.Split(text)
	if err != nil {
		t.Fatal(err)
	}
	equalJSON(t, again, graph)
	equalJSON(t, againEditor, editor)
}

func TestSplitRejectsUnusableText(t *testing.T) {
	for name, text := range map[string]string{
		"syntax":              `{"nodes": {`,
		"empty":               ``,
		"null":                `null`,
		"array":               `[]`,
		"number out of range": `{"max_steps":1e999999}`,
		"duplicate":           `{"nodes":{},"nodes":{}}`,
		"nested":              `{"nodes":{"a":{"type":"finish","type":"message"}}}`,
		"null byte":           `{"nodes":{"a":{"text":"x\u0000"}}}`,
		"null key":            `{"nodes":{"a\u0000":{}}}`,
		"editor not map":      `{"editor":[]}`,
	} {
		if _, _, err := domain.Split(text); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
}

func TestFormFollowsOrderStructure(t *testing.T) {
	g, ok := domain.Form(orderJSON(t))
	if !ok || g.Texts().Agreement != "Спасибо за согласие!" {
		t.Fatal("template is not form compatible")
	}
	text := g.Texts()
	text.Question = "Вы подтверждаете заказ {{order_id}}?"
	g.SetTexts(text)
	raw, err := json.Marshal(g)
	if err != nil {
		t.Fatal(err)
	}
	if again, ok := domain.Form(raw); !ok || again.Texts() != text {
		t.Fatal("form edit was lost")
	}

	custom := func(edit func(map[string]any)) json.RawMessage {
		var m map[string]any
		if err := json.Unmarshal(orderJSON(t), &m); err != nil {
			t.Fatal(err)
		}
		edit(m)
		raw, err := json.Marshal(m)
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}
	node := func(m map[string]any, id string) map[string]any {
		return m["nodes"].(map[string]any)[id].(map[string]any)
	}
	for name, raw := range map[string]json.RawMessage{
		"empty": json.RawMessage(`{}`),
		"extra node": custom(func(m map[string]any) {
			m["nodes"].(map[string]any)["more"] = map[string]any{"type": "finish", "text": "x"}
		}),
		"missing node":  custom(func(m map[string]any) { delete(m["nodes"].(map[string]any), "undecided") }),
		"moved edge":    custom(func(m map[string]any) { node(m, "question")["transitions"].(map[string]any)["no"] = "agreement" }),
		"changed type":  custom(func(m map[string]any) { node(m, "greeting")["type"] = "finish" }),
		"unknown field": custom(func(m map[string]any) { m["note"] = "x" }),
		"absent text":   custom(func(m map[string]any) { delete(node(m, "greeting"), "text") }),
	} {
		if _, ok := domain.Form(raw); ok {
			t.Errorf("%s is form compatible", name)
		}
	}
}

func TestStartingGraphsCompile(t *testing.T) {
	for name, raw := range map[string]json.RawMessage{"minimal": domain.Minimal(), "order": orderJSON(t)} {
		if _, err := dialogue.Compile(raw); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, ok := domain.Form(domain.Minimal()); ok {
		t.Error("minimal example must not pretend to be the template")
	}
}

func TestImportSupportsEveryStepKind(t *testing.T) {
	text := `{
  "start_node": "hello", "mode": "hybrid", "max_clarifications": 2,
  "editor": {"layout": {"hello": [10, 20]}},
  "nodes": {
    "hello": {"type": "message", "text": "Добрый день", "next": "ask"},
    "ask": {"type": "question", "text": "Вам удобно?", "transitions": {
      "yes": "done", "no": "bye", "unknown": "again", "repeat": "ask", "silence": "again"}},
    "again": {"type": "question", "text": "Повторите, да или нет?", "transitions": {
      "yes": "done", "no": "bye", "unknown": "bye", "silence": "bye"}},
    "done": {"type": "finish", "text": "Спасибо", "result": {"code": "agreed", "name": "Согласие"}},
    "bye": {"type": "finish", "text": "До свидания"}
  }}`
	graph, editor, err := domain.Split(text)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(graph), "editor") || !strings.Contains(string(editor), "layout") {
		t.Fatal(string(graph), string(editor))
	}
	if _, err := dialogue.Compile(graph); err != nil {
		t.Fatal(err)
	}
}

func TestTextIgnoresKeyOrder(t *testing.T) {
	a, err := domain.Text([]byte(`{"nodes":{"b":{"type":"finish","text":"x"},"a":{"text":"y","type":"finish"}},"start_node":"a"}`), []byte(`{"z":1,"y":2}`))
	if err != nil {
		t.Fatal(err)
	}
	b, err := domain.Text([]byte(`{"start_node":"a","nodes":{"a":{"type":"finish","text":"y"},"b":{"text":"x","type":"finish"}}}`), []byte(`{"y":2,"z":1}`))
	if err != nil || a != b {
		t.Fatalf("%v\n%s\n%s", err, a, b)
	}
}

func TestEditorTextFitsBackIntoDraft(t *testing.T) {
	graph := []byte(`{"steps":[` + strings.Repeat("0,", domain.MaxSource/5) + `1]}`)
	text, err := domain.Text(graph, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(text) > domain.MaxSource {
		t.Fatalf("editor text needs %d bytes to copy %d bytes", len(text), len(graph))
	}
	equalJSON(t, graph, []byte(text))
}
