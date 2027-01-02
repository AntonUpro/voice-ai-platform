package dialogue_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/AntonUpro/voice-ai-platform/internal/dialogue"
)

func TestOrderConfirmation(t *testing.T) {
	for _, tc := range []struct {
		input string
		want  dialogue.Intent
	}{
		{" Да! ", dialogue.Yes}, {"нет.", dialogue.No}, {"да нет", dialogue.Unknown}, {"не знаю", dialogue.Unknown},
	} {
		t.Run(tc.input, func(t *testing.T) {
			s := dialogue.Start()
			if s.Text != "Подтверждаете заказ?" {
				t.Fatal(s)
			}
			s = s.Next(tc.input)
			if tc.want == dialogue.Unknown {
				if s.Done() || s.Text != "Уточните, пожалуйста, да или нет?" {
					t.Fatal(s)
				}
				s = s.Next(tc.input)
			}
			if !s.Done() || s.Intent != tc.want || s.Next("да") != s {
				t.Fatal(s)
			}
		})
	}
}

func TestRepeat(t *testing.T) {
	const raw = `{"start_node":"ask","nodes":{
 "ask":{"type":"question","text":"Заказ?","transitions":{"yes":"done","no":"done","unknown":"other","repeat":"ask"}},
 "other":{"type":"finish","text":"Не понял"},
 "done":{"type":"finish","text":"Спасибо"}}}`
	g, err := dialogue.Load([]byte(raw), nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, text := range []string{" Повторите! ", "ПОВТОРИТЕ,   пожалуйста.", "повторите пожалуйста"} {
		question := g.Start().Next(text)
		if question.Done() || question.NodeID() != "ask" || question.Text != "Заказ?" {
			t.Fatal(question)
		}
		if end := question.Next(text); end.Outcome != dialogue.MaxClarificationsReached || end.Intent != dialogue.Unknown {
			t.Fatal(end)
		}
	}
	if end := g.Start().Next("да, повторите"); end.NodeID() != "other" {
		t.Fatal(end)
	}
	limited, err := dialogue.Load([]byte(strings.Replace(raw, `"nodes"`, `"max_steps":1,"nodes"`, 1)), nil)
	if err != nil {
		t.Fatal(err)
	}
	if end := limited.Start().Next("повторите"); end.Outcome != dialogue.MaxStepsReached {
		t.Fatal(end)
	}
}

// A simulation rebuilds the scenario for every reply and resumes the stored
// position, including the clarification budget already spent.
func TestResumeStoredPosition(t *testing.T) {
	const raw = `{"start_node":"ask","nodes":{
 "ask":{"type":"question","text":"Заказ?","transitions":{"yes":"done","no":"done","unknown":"ask"}},
 "done":{"type":"finish","text":"Спасибо"}}}`
	load := func() *dialogue.Scenario {
		g, err := dialogue.Load([]byte(raw), nil)
		if err != nil {
			t.Fatal(err)
		}
		return g
	}
	question := load().Start().Next("не знаю")
	if question.Done() || question.Text != "Заказ?" {
		t.Fatal(question)
	}
	resumed := load().Resume(question.Position())
	if end := resumed.Next("не знаю"); end.Outcome != dialogue.MaxClarificationsReached {
		t.Fatal("clarifications were reset", end)
	}
	if end := resumed.Next("нет"); end.Outcome != dialogue.Finished || end.Intent != dialogue.No || end.Text != "Спасибо" {
		t.Fatal(end)
	}
}

func TestNextStepsExposeConfiguredBranches(t *testing.T) {
	raw := `{"start_node":"ask","nodes":{
 "ask":{"type":"question","text":"Заказ?","transitions":{"yes":"done","no":"other","unknown":"ask","silence":"ask"}},
 "other":{"type":"finish","text":"Отказ"},
 "done":{"type":"finish","text":"Спасибо"}}}`
	g, err := dialogue.Load([]byte(raw), nil)
	if err != nil {
		t.Fatal(err)
	}
	got := g.Start().NextSteps()
	want := []dialogue.Transition{
		{Intent: dialogue.Yes, Step: "done"},
		{Intent: dialogue.No, Step: "other"},
		{Intent: dialogue.Unknown, Step: "ask"},
		{Intent: dialogue.Intent("silence"), Step: "ask"},
	}
	if !slices.Equal(got, want) {
		t.Fatal(got)
	}
	if len(g.Start().Next("да").NextSteps()) != 0 {
		t.Fatal("a finish step must not offer transitions")
	}
}
