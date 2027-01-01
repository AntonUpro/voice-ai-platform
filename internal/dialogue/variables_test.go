package dialogue_test

import (
	"errors"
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
	if _, p := prepare(x + "!"); p == nil || p.Step != "a" || p.Field != "reply.text" {
		t.Fatal(p)
	}
	if s, p := prepare(""); p != nil || s.Start().Text != "Я!" {
		t.Fatal(p)
	}
	empty, err := dialogue.Compile([]byte(`{"start_node":"a","nodes":{"a":{"type":"finish","text":"{{x}}"}}}`))
	if err != nil {
		t.Fatal(err)
	}
	if _, p := empty.Prepare([]dialogue.Variable{{Name: "x", Type: "text"}}, nil, dialogue.SystemValues{}); p == nil || p.Step != "a" || p.Field != "reply.text" {
		t.Fatal(p)
	}
}

func TestInvalidPlaceholderLocation(t *testing.T) {
	_, err := dialogue.Compile([]byte(strings.Replace(script, "До свидания!", "секрет {{order.id}}", 1)))
	var p *dialogue.Problem
	if !errors.As(err, &p) || p.Step != "end" || p.Field != "text" || strings.Contains(err.Error(), "секрет") {
		t.Fatal(err)
	}
}

func TestMissingAgentNameCannotComeFromInput(t *testing.T) {
	template, err := dialogue.Compile([]byte(strings.Replace(script, "{{id}}", "{{agent_name}}", 1)))
	if err != nil {
		t.Fatal(err)
	}
	_, p := template.Prepare(nil, map[string]string{"agent_name": "Подмена"}, dialogue.SystemValues{})
	if p == nil || p.Step != "ask" || p.Field != "agent_name" {
		t.Fatal(p)
	}
}

func TestPrepareReportsSameBranchFirst(t *testing.T) {
	template, err := dialogue.Compile([]byte(`{"start_node":"q","nodes":{
		"q":{"type":"question","text":"Заказ?","transitions":{"yes":"agreement","no":"refusal","unknown":"refusal"}},
		"agreement":{"type":"finish","text":"{{note}}"},
		"refusal":{"type":"finish","text":"{{note}}"}
	}}`))
	if err != nil {
		t.Fatal(err)
	}
	for range 50 {
		_, p := template.Prepare([]dialogue.Variable{{Name: "note", Type: "text"}}, nil, dialogue.SystemValues{})
		if p == nil || p.Step != "agreement" || p.Field != "reply.text" {
			t.Fatal(p)
		}
	}
}
