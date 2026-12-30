package dialogue_test

import (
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
		intent dialogue.Intent
		count  int
	}{{dialogue.Yes, 4}, {dialogue.Unknown, 2}, {"invented", 2}} {
		step := g.Start()
		for i := 0; i < test.count; i++ {
			if step.Done() {
				t.Fatal("early stop", i)
			}
			step = step.Advance(test.intent)
		}
		if !step.Done() || step.Intent != dialogue.Unknown {
			t.Fatal(step)
		}
	}
	if end := start.Next("нет"); end.Intent != dialogue.No || end.Text != "До свидания!" {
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
