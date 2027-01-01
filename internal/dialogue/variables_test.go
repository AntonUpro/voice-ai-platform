package dialogue_test

import (
	"strings"
	"testing"

	"github.com/AntonUpro/voice-ai-platform/internal/dialogue"
)

func TestPrepareOrder(t *testing.T) {
	template, err := dialogue.Compile([]byte(strings.Replace(script, "Заказ {{id}}?", "{{agent_name}}, {{organization_name}}. Заказ {{id}} на {{amount}}?{{extra}}{{note}}", 1)))
	if err != nil {
		t.Fatal(err)
	}
	values := map[string]string{"id": "001452", "amount": "21.02", "agent_name": "Подмена", "organization_name": "Подмена"}
	scenario, problem := template.Prepare([]dialogue.Variable{
		{Name: "id", Type: "text", Required: true}, {Name: "amount", Type: "rubles"}, {Name: "extra", Type: "text"}, {Name: "note", Type: "text", DefaultValue: "{{id}}"},
	}, values, dialogue.SystemValues{Agent: "Анна", Organization: "Магазин"})
	if problem != nil {
		t.Fatal(problem)
	}
	if got := scenario.Start().Text; got != "Анна, Магазин. Заказ 001452 на 21 рубль 2 копейки?{{id}}" || values["amount"] != "21.02" {
		t.Fatal(got)
	}
}

func TestPrepareChecksOtherBranches(t *testing.T) {
	template, err := dialogue.Compile([]byte(strings.Replace(script, "До свидания!", "{{value}}", 1)))
	if err != nil {
		t.Fatal(err)
	}
	for _, pair := range [][3]string{{"date", "2025-02-29", "2024-02-29"}, {"time", "3:00", "03:00"}, {"number", "NaN", "-0,2"}, {"rubles", "1.234", "0,01"}, {"text", "x\x00y", "слово"}} {
		defs := []dialogue.Variable{{Name: "id", Type: "text"}, {Name: "value", Type: pair[0], Required: true, DefaultValue: pair[2]}}
		for _, bad := range []string{"", pair[1]} {
			_, p := template.Prepare(defs, map[string]string{"value": bad}, dialogue.SystemValues{})
			if p == nil || p.Step != "end" || p.Field != "value" || bad != "" && strings.Contains(p.Message, bad) {
				t.Fatalf("%s: %+v", pair[0], p)
			}
		}
		if _, p := template.Prepare(defs, map[string]string{"value": pair[2]}, dialogue.SystemValues{}); p != nil {
			t.Fatal(p)
		}
	}
}

func TestPrepareValidatesDeclarations(t *testing.T) {
	template, err := dialogue.Compile([]byte(script))
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"id", "agent_name", "organization_name", "a.b", "1a", "имя", ""} {
		_, p := template.Prepare([]dialogue.Variable{{Name: "id", Type: "text"}, {Name: name, Type: "text"}}, nil, dialogue.SystemValues{})
		if p == nil {
			t.Errorf("accepted %q", name)
		}
	}
}

func TestPreparedReplyLimit(t *testing.T) {
	template, err := dialogue.Compile([]byte(`{"start_node":"a","nodes":{"a":{"type":"message","text":"{{x}}","next":"b"},"b":{"type":"finish","text":"Я!"}}}`))
	if err != nil {
		t.Fatal(err)
	}
	prepare := func(x string) (*dialogue.Scenario, *dialogue.Problem) {
		return template.Prepare([]dialogue.Variable{{Name: "x", Type: "text"}}, map[string]string{"x": x}, dialogue.SystemValues{})
	}
	x := strings.Repeat("Я", 4094)
	if s, p := prepare(x); p != nil || s.Start().Text != x+" Я!" {
		t.Fatal(p)
	}
	for _, bad := range []string{x + "!", ""} {
		if _, p := prepare(bad); p == nil || p.Step != "a" {
			t.Fatal(p)
		}
	}
}
