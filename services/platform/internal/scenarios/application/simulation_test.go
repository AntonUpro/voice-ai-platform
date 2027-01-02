package application_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/AntonUpro/voice-ai-platform/internal/dialogue"
	agents "github.com/AntonUpro/voice-ai-platform/services/platform/internal/agents/domain"
	identity "github.com/AntonUpro/voice-ai-platform/services/platform/internal/identity/application"
	"github.com/AntonUpro/voice-ai-platform/services/platform/internal/scenarios/application"
)

// Simulations are keyed by organization and initiator like the table.
func (v view) CreateSimulation(_ context.Context, s application.SimulationSnapshot, p dialogue.Position) (string, error) {
	if v.store.simulations == nil {
		v.store.simulations = map[string]application.Simulation{}
	}
	id := fmt.Sprintf("33333333-3333-4333-8333-%012d", len(v.store.simulations)+1)
	v.store.simulations[v.org+"/"+id] = application.Simulation{Snapshot: s, Progress: application.Progress{Position: p}}
	return id, nil
}

func (v view) LockSimulation(_ context.Context, id string) (application.Simulation, error) {
	if s, ok := v.store.simulations[v.org+"/"+id]; ok {
		return s, nil
	}
	return application.Simulation{}, application.ErrNotFound
}

func (v view) SaveSimulation(_ context.Context, id string, p application.Progress) error {
	s := v.store.simulations[v.org+"/"+id]
	s.Progress = p
	v.store.simulations[v.org+"/"+id] = s
	return nil
}

func (v view) RecordClassification(context.Context, string, int) error { return nil }

func (v view) DeleteSimulation(_ context.Context, id string) error {
	if _, ok := v.store.simulations[v.org+"/"+id]; !ok {
		return application.ErrNotFound
	}
	delete(v.store.simulations, v.org+"/"+id)
	return nil
}

const deliveryGraph = `{"start_node":"ask","max_clarifications":2,"nodes":{
 "ask":{"type":"question","text":"{{agent_name}}: заказ {{order_number}}?","transitions":{"yes":"when","no":"refused","unknown":"ask","repeat":"ask","silence":"ask"}},
 "when":{"type":"question","text":"Удобно завтра?","transitions":{"yes":"agreed","no":"moved","unknown":"when"}},
 "agreed":{"type":"finish","text":"До завтра","result":{"code":"agreed","name":"Согласие"}},
 "moved":{"type":"finish","text":"Перенесём","result":{"code":"moved","name":"Перенос"}},
 "refused":{"type":"finish","text":"Отменяем","result":{"code":"refused","name":"Отказ"}}}}`

func simulationStore() (*store, application.Selection) {
	db := newStore()
	db.snapshot.OrganizationName = "Магазин"
	db.snapshot.Scenario = application.Configuration{Mode: "scripted", Language: "ru", Graph: json.RawMessage(deliveryGraph),
		Variables: []dialogue.Variable{{Name: "order_number", Type: "text", Required: true, Example: "001452"}}}
	return db, application.Selection{ScenarioID: "22222222-2222-4222-8222-222222222222", TestOnly: true}
}

func TestSimulationWalksTheGraphFromStoredPositions(t *testing.T) {
	db, q := simulationStore()
	svc := db.Service()
	_, problem, err := svc.StartSimulation(t.Context(), "", "org", q, map[string]string{})
	if err != nil || problem == nil || problem.Field != "order_number" || problem.Step != "ask" || len(db.simulations) != 0 {
		t.Fatal("missing input must be rejected before the first reply", problem, err)
	}
	start, problem, err := svc.StartSimulation(t.Context(), "", "org", q, map[string]string{"order_number": "001452", "unknown": "x"})
	if err != nil || problem != nil || start.Text != "Алиса: заказ 001452?" || start.Outcome != "" {
		t.Fatal(start, problem, err)
	}
	if v := db.simulations["org/"+start.ID].Snapshot.Values; len(v) != 1 || !db.simulations["org/"+start.ID].Snapshot.Drafts {
		t.Fatal("undeclared input is stored", v)
	}
	send := func(kind, text string) application.SimulationState {
		t.Helper()
		out, err := svc.SendSimulationEvent(t.Context(), "", "org", start.ID, application.SimulationEvent{Kind: kind, Text: text})
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	// A coworker's save after start cannot change the open test.
	db.snapshot.Scenario.Graph = json.RawMessage(`{}`)
	if s := send("silence", ""); s.Text != "Алиса: заказ 001452?" || s.Outcome != "" {
		t.Fatal(s)
	}
	if s := send("repeat", ""); s.Text != "Алиса: заказ 001452?" || s.Outcome != "" {
		t.Fatal(s)
	}
	if s := send("text", "да"); s.Text != "Удобно завтра?" {
		t.Fatal(s)
	}
	end := send("text", "нет")
	if end.Outcome != "finish" || end.Intent != "no" || end.Result == nil || end.Result.Code != "moved" || end.Text != "Перенесём" {
		t.Fatal(end)
	}
	if _, err := svc.SendSimulationEvent(t.Context(), "", "org", start.ID, application.SimulationEvent{Kind: "text", Text: "да"}); !errors.Is(err, application.ErrNotFound) {
		t.Fatal("a finished test must release its state", err)
	}
}

func TestSimulationLimitsStopAndAccess(t *testing.T) {
	db, q := simulationStore()
	svc := db.Service()
	values := map[string]string{"order_number": "1"}
	start, _, err := svc.StartSimulation(t.Context(), "", "org", q, values)
	if err != nil {
		t.Fatal(err)
	}
	var s application.SimulationState
	for range 3 {
		s, err = svc.SendSimulationEvent(t.Context(), "", "org", start.ID, application.SimulationEvent{Kind: "text", Text: "не знаю"})
	}
	if err != nil || s.Outcome != "max_clarifications" || s.Result != nil {
		t.Fatal("limit stop must keep its reason without a result", s, err)
	}

	start, _, _ = svc.StartSimulation(t.Context(), "", "org", q, values)
	for _, bad := range []application.SimulationEvent{{Kind: "text"}, {Kind: "text", Text: "a\x00"}, {Kind: "text", Text: strings.Repeat("я", 5000)}, {Kind: "dtmf"}} {
		if _, err := svc.SendSimulationEvent(t.Context(), "", "org", start.ID, bad); !errors.Is(err, application.ErrInvalid) {
			t.Fatal(bad.Kind, err)
		}
	}
	if _, err := svc.SendSimulationEvent(t.Context(), "", "org2", start.ID, application.SimulationEvent{Kind: "silence"}); !errors.Is(err, application.ErrNotFound) {
		t.Fatal("another organization continued the test", err)
	}
	// Losing draft access ends the test on the next request.
	db.simulations["viewer/"+start.ID] = db.simulations["org/"+start.ID]
	if _, err := svc.SendSimulationEvent(t.Context(), "", "viewer", start.ID, application.SimulationEvent{Kind: "silence"}); !errors.Is(err, identity.ErrForbidden) {
		t.Fatal(err)
	}
	if err := svc.StopSimulation(t.Context(), "", "org", start.ID); err != nil || len(db.simulations) != 1 {
		t.Fatal(err, db.simulations)
	}
	if _, _, err := svc.StartSimulation(t.Context(), "", "viewer", q, values); !errors.Is(err, identity.ErrForbidden) {
		t.Fatal("viewer tested a draft", err)
	}
	published := application.Selection{ScenarioID: q.ScenarioID, ScenarioVersion: 1, TestOnly: true}
	if _, _, err := svc.StartSimulation(t.Context(), "", "viewer", published, values); !errors.Is(err, identity.ErrForbidden) {
		t.Fatal("viewer supplied custom data", err)
	}
	if s, _, err := svc.StartSimulation(t.Context(), "", "viewer", published, nil); err != nil || s.Text != "Алиса: заказ 001452?" {
		t.Fatal("viewer needs synthetic examples", s, err)
	}
}

func TestHybridChat(t *testing.T) {
	for _, tc := range []struct {
		reply  dialogue.Intent
		err    error
		want   string
		failed bool
	}{
		{dialogue.Yes, nil, "Удобно завтра?", false},
		{"finish", nil, "Анна: заказ 001452?", true},
		{dialogue.No, errors.New("offline"), "Анна: заказ 001452?", true},
		{dialogue.Unknown, nil, "Анна: заказ 001452?", false},
	} {
		db, q := simulationStore()
		q.AgentID = "11111111-1111-4111-8111-111111111111"
		db.snapshot.Scenario.Mode = "hybrid"
		db.snapshot.Agent.Name = "Анна"
		hint := "Заказы"
		db.snapshot.Agent.ClassificationContext = &hint
		db.snapshot.Agent.Speech = &agents.Speech{Language: "ru", ASR: "asr", TTS: "tts", Voice: "voice", LLM: "llm"}
		svc := db.Service()
		svc.Models = agents.Catalog{{ID: "asr", Kind: agents.ASR, Language: "ru"}, {ID: "tts", Kind: agents.TTS, Language: "ru", Voices: []agents.Voice{{ID: "voice"}}}, {ID: "llm", Kind: agents.LLM, Language: "ru"}}
		calls := 0
		svc.Classify = func(_ context.Context, model, instructions string, question dialogue.Question, text string) (dialogue.Intent, int, error) {
			calls++
			if model != "llm" || instructions != "Заказы" || text != "конечно" || !strings.Contains(question.Template, "заказ") {
				t.Fatal(model, instructions, question, text)
			}
			return tc.reply, 12, tc.err
		}
		start, p, err := svc.StartSimulation(t.Context(), "", "org", q, map[string]string{"order_number": "001452"})
		if err != nil || p != nil || start.ID == "" {
			t.Fatal(start, p, err)
		}
		hint = "Другое"
		e := application.SimulationEvent{ID: "one", Kind: "text", Text: "конечно"}
		for range 2 {
			state, err := svc.SendSimulationEvent(t.Context(), "", "org", start.ID, e)
			if err != nil || state.Text != tc.want || state.ModelFailed != tc.failed || state.Position != 1 || calls != 1 || tc.failed && state.Intent != "unknown" {
				t.Fatal(state, err, calls)
			}
		}
		for _, conflict := range []application.SimulationEvent{
			{ID: "one", Kind: "text", Text: "другой ответ"},
			{ID: "other", Kind: "text", Text: "конечно"},
		} {
			if _, err := svc.SendSimulationEvent(t.Context(), "", "org", start.ID, conflict); !errors.Is(err, application.ErrEventConflict) || calls != 1 {
				t.Fatal("conflicting answer", err, calls)
			}
		}
		e = application.SimulationEvent{ID: "two", Position: 1, Kind: "text", Text: "нет"}
		for range 2 {
			end, err := svc.SendSimulationEvent(t.Context(), "", "org", start.ID, e)
			if err != nil || end.Outcome != "finish" || calls != 1 {
				t.Fatal(end, err, calls)
			}
		}
	}
}
