package dialogue_test

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/AntonUpro/voice-ai-platform/internal/dialogue"
)

const script = `{
 "start_node":"ask","max_steps":4,"max_clarifications":1,
 "nodes":{
  "ask":{"type":"question","text":"Заказ {{id}}?", "transitions":{"yes":"ask","no":"end","unknown":"ask","silence":"end"}},
  "end":{"type":"finish","text":"До свидания!"}
 }
}`

func TestGraphLimits(t *testing.T) {
	vars := map[string]string{"id": "{{literal}}"}
	g, err := dialogue.Load([]byte(script), vars)
	if err != nil {
		t.Fatal(err)
	}
	vars["id"] = "changed"
	start := g.Start()
	if start.Text != "Заказ {{literal}}?" {
		t.Fatal(start)
	}
	for _, test := range []struct {
		intent  dialogue.Intent
		count   int
		outcome dialogue.Outcome
	}{{dialogue.Yes, 4, dialogue.MaxStepsReached}, {dialogue.Unknown, 2, dialogue.MaxClarificationsReached}, {"invented", 2, dialogue.MaxClarificationsReached}} {
		step := g.Start()
		for i := 0; i < test.count; i++ {
			if step.Done() {
				t.Fatal("early stop", i)
			}
			step = step.Advance(test.intent)
		}
		if !step.Done() || step.Intent != dialogue.Unknown || step.Outcome != test.outcome || step.NodeID() != "" || step.Next("нет") != step {
			t.Fatal(step)
		}
	}
	if end := start.Next("нет"); end.Outcome != dialogue.Finished || end.NodeID() != "end" || end.Intent != dialogue.No || end.Text != "До свидания!" {
		t.Fatal(end)
	}
}

func TestInvalidGraph(t *testing.T) {
	for _, tc := range []struct{ from, to string }{
		{"{{id}}", "{{missing}}"}, {"{{id}}", "{{id}"}, {`"no":"end"`, `"no":"missing"`},
		{`"unknown":"ask",`, ""}, {`"ask","max_steps"`, `"missing","max_steps"`},
		{`"type":"finish"`, `"type":"tool","tool":"confirm_order"`},
		{`"type":"finish"`, `"type":"message","next":"end"`},
		{`"type":"finish"`, `"type":"question","transitions":{"yes":"ask","no":"ask","unknown":"ask"}`},
		{`"nodes":{`, `"nodes":{"unused":{"type":"finish","text":"x"},`},
		{`"max_steps":4`, `"max_steps":0`}, {`"max_clarifications":1`, `"max_clarifications":-1`},
		{`"yes":"ask"`, `"maybe":"ask"`}, {`"type":"finish"`, `"type":"finish","next":"ask"`},
	} {
		raw := strings.Replace(script, tc.from, tc.to, 1)
		if _, err := dialogue.Load([]byte(raw), map[string]string{"id": "7"}); err == nil {
			t.Errorf("accepted %s", raw)
		}
	}
}

func TestCombinedReply(t *testing.T) {
	const raw = `{"start_node":"ask","nodes":{
 "ask":{"type":"question","text":"Да?","transitions":{"yes":"first","no":"end","unknown":"end"}},
 "first":{"type":"message","text":"{{prefix}}","next":"second"},
 "second":{"type":"message","text":"А","next":"end"},
 "end":{"type":"finish","text":"Б"}
 }}`
	prefix := strings.Repeat("я", 4093)
	g, err := dialogue.Load([]byte(raw), map[string]string{"prefix": prefix})
	if err != nil {
		t.Fatal(err)
	}
	if got := g.Start().Next("да").Text; len(got) != 8192 || got != prefix+" А Б" {
		t.Fatal(len(got))
	}
	for _, value := range []string{prefix + "!", "private\x00value"} {
		_, err := dialogue.Load([]byte(raw), map[string]string{"prefix": value})
		if err == nil || strings.Contains(err.Error(), value) || strings.Contains(err.Error(), "private") {
			t.Errorf("expected safe error for invalid text, got %v", err)
		}
	}
}

func TestTemplateBindings(t *testing.T) {
	template, err := dialogue.Compile([]byte(script))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := template.Bind(nil); err == nil || !strings.Contains(err.Error(), `"ask"`) || !strings.Contains(err.Error(), `"id"`) {
		t.Fatalf("missing node or variable: %v", err)
	}
	vars := map[string]string{"id": "{{literal}}"}
	a, err := template.Bind(vars)
	if err != nil {
		t.Fatal(err)
	}
	vars["id"] = "42"
	b, err := template.Bind(vars)
	if err != nil {
		t.Fatal(err)
	}
	if a.Start().Text != "Заказ {{literal}}?" || b.Start().Text != "Заказ 42?" {
		t.Fatal("bindings changed")
	}
}

func TestCompileRejectsInvalidTemplate(t *testing.T) {
	for _, replacement := range []string{`"text":"{{bad-name}}"`, `"text":"ok","text":"duplicate"`, `"text":"a\u0000b"`, `"text":" "`} {
		raw := strings.Replace(script, `"text":"Заказ {{id}}?"`, replacement, 1)
		if _, err := dialogue.Compile([]byte(raw)); err == nil {
			t.Errorf("accepted %s", replacement)
		}
	}
}

func TestFinishResult(t *testing.T) {
	const annotated = `"type":"finish","result":{"code":"later","name":"Перенос"}`
	load := func(source string) *dialogue.Scenario {
		t.Helper()
		scenario, err := dialogue.Load([]byte(source), map[string]string{"id": "1452"})
		if err != nil {
			t.Fatal(err)
		}
		return scenario
	}
	if load(script).Start().Next("нет").Result != nil || dialogue.Order().Start().Next("да").Result != nil {
		t.Fatal("legacy scenario acquired a business result")
	}
	source := strings.Replace(script, `"type":"finish"`, annotated, 1)
	start := load(source).Start()
	end := start.Next("нет")
	if end.Result == nil || end.Result.Code != "later" || end.Result.Name != "Перенос" {
		t.Fatal(end)
	}
	end.Result.Name = "Изменено"
	if start.Next("нет").Result.Name != "Перенос" {
		t.Fatal("result leaked to another run")
	}
	for _, invalid := range []string{
		strings.Replace(source, `"later"`, `""`, 1),
		strings.Replace(source, `"Перенос"`, `" "`, 1),
		strings.Replace(script, `"type":"question"`, `"type":"question","result":{"code":"x","name":"Y"}`, 1),
	} {
		if _, err := dialogue.Compile([]byte(invalid)); err == nil {
			t.Fatal("accepted invalid result", invalid)
		}
	}
}

func TestGraphProblemLocation(t *testing.T) {
	for _, tc := range []struct{ from, to, step, field string }{
		{`"start_node":"ask"`, `"start_node":"missing"`, "", "start_node"},
		{`"type":"finish"`, `"type":"tool"`, "end", "type"},
		{`"no":"end"`, `"no":"missing"`, "ask", "transitions.no"},
		{`"unknown":"ask",`, "", "ask", "transitions.unknown"},
		{`"nodes":{`, `"nodes":{"lost":{"type":"finish","text":"x"},`, "lost", "nodes"},
		{`"type":"finish"`, `"type":"message","next":"end"`, "ask", "transitions.yes"},
		{`"max_steps":4`, `"max_steps":65`, "", "max_steps"},
	} {
		_, err := dialogue.Compile([]byte(strings.Replace(script, tc.from, tc.to, 1)))
		p, ok := errors.AsType[*dialogue.Problem](err)
		if !ok || p.Step != tc.step || p.Field != tc.field || p.Message == "" {
			t.Errorf("%s: %v", tc.from, err)
		}
	}
}

func TestDraftAdmission(t *testing.T) {
	source := strings.Replace(script, `"type":"finish"`, `"type":"finish","result":{"code":"x","name":"Конец"}`, 1)
	defs := []dialogue.Variable{{Name: "id", Type: "text", Required: true}}
	for _, tc := range []struct {
		source      string
		defs        []dialogue.Variable
		step, field string
	}{
		{script, defs, "end", "result"},
		{source, nil, "ask", "id"},
		{strings.Replace(source, "Заказ", strings.Repeat("я", 4097), 1), defs, "ask", "reply.text"},
	} {
		template, _, p := dialogue.CompileDraft([]byte(tc.source), tc.defs)
		if template != nil || p == nil || p.Step != tc.step || p.Field != tc.field {
			t.Fatal(template, p)
		}
	}
	long := strings.Replace(strings.Replace(source, `,"silence":"end"`, "", 1), "Заказ", strings.Repeat("я", 3000), 1)
	template, warnings, p := dialogue.CompileDraft([]byte(long), defs)
	if template == nil || p != nil || len(warnings) != 2 || warnings[0].Step != "ask" || warnings[1].Step != "ask" {
		t.Fatal(warnings, p)
	}
}

func TestDraftLimits(t *testing.T) {
	var defs []dialogue.Variable
	for i := range 101 {
		defs = append(defs, dialogue.Variable{Name: fmt.Sprintf("v%d", i), Type: "text"})
	}
	graph := func(count int) []byte {
		var nodes []string
		for i := 1; i < count; i++ {
			nodes = append(nodes, fmt.Sprintf(`"%d":{"type":"message","text":"Я","next":"%d"}`, i, i+1))
		}
		nodes = append(nodes, fmt.Sprintf(`"%d":{"type":"finish","text":"!","result":{"code":"ok","name":"Конец"}}`, count))
		return []byte(`{"start_node":"1","nodes":{` + strings.Join(nodes, ",") + `}}`)
	}
	for _, tc := range []struct {
		nodes, variables int
		field            string
	}{{256, 100, ""}, {257, 100, "nodes"}, {256, 101, "variables"}} {
		template, _, p := dialogue.CompileDraft(graph(tc.nodes), defs[:tc.variables])
		if tc.field == "" {
			if template == nil || p != nil {
				t.Fatal(p)
			}
		} else if template != nil || p == nil || p.Field != tc.field {
			t.Fatal(p)
		}
	}
	for count, want := range map[int]dialogue.Outcome{64: dialogue.Finished, 65: dialogue.MaxStepsReached} {
		scenario, err := dialogue.Load(graph(count), nil)
		if err != nil {
			t.Fatal(err)
		}
		if got := scenario.Start().Outcome; got != want {
			t.Fatal(count, got)
		}
	}
}

func TestRepeatAndSilenceShareClarifications(t *testing.T) {
	raw := strings.Replace(script, `"silence":"end"`, `"silence":"ask","repeat":"ask"`, 1)
	scenario, err := dialogue.Load([]byte(raw), map[string]string{"id": "1"})
	if err != nil {
		t.Fatal(err)
	}
	retry, ok := scenario.Start().Silence()
	if !ok || retry.Done() || retry.Advance(dialogue.Repeat).Outcome != dialogue.MaxClarificationsReached {
		t.Fatal(retry)
	}
	end, ok := scenario.Start().Advance(dialogue.Repeat).Silence()
	if !ok || end.Outcome != dialogue.MaxClarificationsReached {
		t.Fatal(end)
	}
}

func TestTemplateExposesModeAndResults(t *testing.T) {
	tpl, err := dialogue.Compile([]byte(`{"mode":"hybrid","start_node":"a","nodes":{"a":{"type":"message","text":"x","next":"b"},"b":{"type":"finish","text":"y","result":{"code":"done","name":"Готово"}}}}`))
	if err != nil {
		t.Fatal(err)
	}
	results := tpl.Results()
	if tpl.Mode() != "hybrid" || len(results) != 1 || results["b"] != (dialogue.Result{Code: "done", Name: "Готово"}) {
		t.Fatal(tpl.Mode(), results)
	}
	results["b"] = dialogue.Result{}
	if tpl.Results()["b"].Code != "done" {
		t.Fatal("Results must return a copy")
	}
}
