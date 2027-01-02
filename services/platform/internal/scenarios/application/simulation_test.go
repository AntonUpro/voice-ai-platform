package application_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/AntonUpro/voice-ai-platform/internal/dialogue"
	agents "github.com/AntonUpro/voice-ai-platform/services/platform/internal/agents/domain"
	identity "github.com/AntonUpro/voice-ai-platform/services/platform/internal/identity/application"
	"github.com/AntonUpro/voice-ai-platform/services/platform/internal/scenarios/application"
)

// Simulations are keyed by organization and initiator like the table.
func (v view) CreateSimulation(_ context.Context, s application.Simulation) (string, error) {
	if v.store.simulations == nil {
		v.store.simulations = map[string]application.Simulation{}
	}
	id := fmt.Sprintf("33333333-3333-4333-8333-%012d", len(v.store.simulations)+1)
	v.store.simulations[v.org+"/"+id] = s
	return id, nil
}

func (v view) LockSimulation(_ context.Context, id string) (application.Simulation, error) {
	if s, ok := v.store.simulations[v.org+"/"+id]; ok {
		return s, nil
	}
	return application.Simulation{}, application.ErrNotFound
}

func (v view) SaveSimulation(_ context.Context, id string, p application.Progress, now time.Time) error {
	s := v.store.simulations[v.org+"/"+id]
	s.Progress = p
	s.UpdatedAt = now
	v.store.simulations[v.org+"/"+id] = s
	return nil
}

func (v view) ReserveClassification(context.Context, string) (string, error) {
	return "reservation", v.store.limitErr
}
func (s *store) FinishClassification(_ context.Context, _, _ string, n int) error {
	s.tokens += n
	return nil
}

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
	current, err := svc.SendSimulationEvent(t.Context(), "", "org", start.ID, application.SimulationEvent{ID: "stale", Kind: "repeat"})
	if !errors.Is(err, application.ErrEventConflict) || current.Position != 3 || current.Text != "Удобно завтра?" {
		t.Fatal(current, err)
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
	viewerStart, _, err := svc.StartSimulation(t.Context(), "", "viewer", published, nil)
	if err != nil || viewerStart.Text != "Алиса: заказ 001452?" {
		t.Fatal("viewer needs synthetic examples", viewerStart, err)
	}
	if viewerStart.Debug != nil {
		t.Fatal("viewer received technical diagnostics on start", viewerStart.Debug)
	}
	event := application.SimulationEvent{ID: "viewer-1", Kind: "silence"}
	for range 2 {
		next, err := svc.SendSimulationEvent(t.Context(), "", "viewer", viewerStart.ID, event)
		if err != nil || next.Debug != nil {
			t.Fatal("viewer received technical diagnostics on event or replay", next, err)
		}
	}
	stored := db.simulations["viewer/"+viewerStart.ID].Progress
	if len(stored.Trace) != 0 {
		t.Fatal("viewer diagnostics were stored", stored.Trace)
	}
	for id, receipt := range stored.Events {
		if receipt.State.Debug != nil {
			t.Fatal("viewer receipt stored diagnostics", id, receipt.State.Debug)
		}
	}
}

func tickingService(db *store) application.Service {
	svc := db.Service()
	start := time.Unix(100, 0)
	var tick int64
	svc.Now = func() time.Time {
		tick++
		return start.Add(time.Duration(tick) * 5 * time.Millisecond)
	}
	return svc
}

func TestSimulationDebugExplainsDeliveryResults(t *testing.T) {
	values := map[string]string{"order_number": "001452"}
	first, q := simulationStore()
	svc := tickingService(first)
	start, problem, err := svc.StartSimulation(t.Context(), "", "org", q, values)
	if err != nil || problem != nil || start.Debug == nil {
		t.Fatal(start, problem, err)
	}
	d := start.Debug
	if d.CurrentStep != "ask" || d.Source != "start" || len(d.Path) != 1 || d.DurationMs == 0 {
		t.Fatal(d)
	}
	if len(d.Variables) != 1 || d.Variables[0] != (application.SimulationDebugVariable{Name: "order_number", Value: "001452"}) {
		t.Fatal("test variables are missing", d.Variables)
	}
	if len(d.NextSteps) != 5 || d.NextSteps[1] != (application.SimulationNextStep{Intent: "no", Step: "refused"}) {
		t.Fatal("delivery branches are missing", d.NextSteps)
	}
	yes, err := svc.SendSimulationEvent(t.Context(), "", "org", start.ID, application.SimulationEvent{ID: "yes", Kind: "text", Text: "да"})
	if err != nil || yes.Text != "Удобно завтра?" || yes.Debug == nil {
		t.Fatal(yes, err)
	}
	if yes.Debug.CurrentStep != "when" || yes.Debug.Intent != "yes" || yes.Debug.Source != "rule" ||
		yes.Debug.Path[len(yes.Debug.Path)-1].From != "ask" || yes.Debug.Path[len(yes.Debug.Path)-1].Step != "when" {
		t.Fatal(yes.Debug)
	}
	end, err := svc.SendSimulationEvent(t.Context(), "", "org", start.ID, application.SimulationEvent{ID: "no", Position: 1, Kind: "text", Text: "нет"})
	if err != nil || end.Result == nil || end.Result.Code != "moved" || end.Debug == nil {
		t.Fatal(end, err)
	}
	if end.Debug.CurrentStep != "moved" || end.Debug.Intent != "no" || end.Debug.Source != "rule" ||
		end.Debug.DurationMs == 0 || len(end.Debug.Errors) != 0 || len(end.Debug.NextSteps) != 0 {
		t.Fatal(end.Debug)
	}
	steps := end.Debug.Path
	if len(steps) != 3 || steps[0].Step != "ask" || steps[1].From != "ask" || steps[1].Step != "when" ||
		steps[2].From != "when" || steps[2].Step != "moved" || steps[2].Outcome != "finish" {
		t.Fatal("first path", steps)
	}

	// Same last answer without the delivery question gives a different result.
	second, _ := simulationStore()
	secondService := tickingService(second)
	refused, problem, err := secondService.StartSimulation(t.Context(), "", "org", q, values)
	if err != nil || problem != nil {
		t.Fatal(refused, problem, err)
	}
	refusedEnd, err := secondService.SendSimulationEvent(t.Context(), "", "org", refused.ID, application.SimulationEvent{ID: "no", Kind: "text", Text: "нет"})
	if err != nil || refusedEnd.Result == nil || refusedEnd.Result.Code != "refused" || refusedEnd.Debug == nil {
		t.Fatal(refusedEnd, err)
	}
	if refusedEnd.Debug.Intent != "no" || refusedEnd.Debug.Source != "rule" ||
		len(refusedEnd.Debug.Path) != 2 || refusedEnd.Debug.Path[1].From != "ask" || refusedEnd.Debug.Path[1].Step != "refused" {
		t.Fatal("second path", refusedEnd.Debug)
	}
	if end.Result.Code == refusedEnd.Result.Code || end.Debug.Path[2].Step == refusedEnd.Debug.Path[1].Step {
		t.Fatal("different paths must explain different results")
	}
}

func TestSimulationDebugDistinguishesFailureSilenceAndLimit(t *testing.T) {
	t.Run("model failure", func(t *testing.T) {
		db, q := simulationStore()
		q.AgentID = "11111111-1111-4111-8111-111111111111"
		db.snapshot.Scenario.Mode = "hybrid"
		db.snapshot.Agent.Name = "Анна"
		secret := "Секретный контекст классификации"
		db.snapshot.Agent.ClassificationContext = &secret
		db.snapshot.Agent.Speech = &agents.Speech{Language: "ru", ASR: "asr", TTS: "tts", Voice: "voice", LLM: "llm"}
		svc := tickingService(db)
		svc.Models = agents.Catalog{
			{ID: "asr", Kind: agents.ASR, Language: "ru"},
			{ID: "tts", Kind: agents.TTS, Language: "ru", Voices: []agents.Voice{{ID: "voice"}}},
			{ID: "llm", Kind: agents.LLM, Language: "ru"},
		}
		svc.Classify = func(context.Context, string, string, dialogue.Question, string) (dialogue.Intent, int, error) {
			return dialogue.Unknown, 0, errors.New("raw upstream error " + secret)
		}
		start, problem, err := svc.StartSimulation(t.Context(), "", "org", q, map[string]string{"order_number": "001452"})
		if err != nil || problem != nil {
			t.Fatal(start, problem, err)
		}
		failed, err := svc.SendSimulationEvent(t.Context(), "", "org", start.ID, application.SimulationEvent{ID: "f", Kind: "text", Text: "непонятно"})
		if err != nil || !failed.ModelFailed || failed.Debug == nil {
			t.Fatal(failed, err)
		}
		d := failed.Debug
		if d.Source != "model_failed" || d.Intent != "unknown" || len(d.Errors) != 1 ||
			d.Errors[0].Code != "model_failed" || d.Path[len(d.Path)-1].Source != "model_failed" {
			t.Fatal(d)
		}
		raw, err := json.Marshal(d)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(raw), secret) || strings.Contains(string(raw), "raw upstream") || strings.Contains(string(raw), "llm") {
			t.Fatal("instructions or raw classifier error leaked into diagnostics", string(raw))
		}
	})

	t.Run("silence", func(t *testing.T) {
		db, q := simulationStore()
		svc := tickingService(db)
		start, _, err := svc.StartSimulation(t.Context(), "", "org", q, map[string]string{"order_number": "001452"})
		if err != nil {
			t.Fatal(err)
		}
		when, err := svc.SendSimulationEvent(t.Context(), "", "org", start.ID, application.SimulationEvent{ID: "yes", Kind: "text", Text: "да"})
		if err != nil {
			t.Fatal(err)
		}
		silent, err := svc.SendSimulationEvent(t.Context(), "", "org", start.ID, application.SimulationEvent{ID: "silence", Position: 1, Kind: "silence"})
		if err != nil || silent.Outcome != string(application.NoResponse) || silent.Debug == nil {
			t.Fatal(silent, err)
		}
		if silent.Debug.Source != "silence" || silent.Debug.Intent != "silence" ||
			len(silent.Debug.Errors) != 1 || silent.Debug.Errors[0].Code != "no_response" ||
			silent.Debug.CurrentStep != "" || silent.Debug.Path[len(silent.Debug.Path)-1].From != when.Debug.CurrentStep {
			t.Fatal(silent.Debug)
		}
	})

	t.Run("clarification limit", func(t *testing.T) {
		db, q := simulationStore()
		svc := tickingService(db)
		start, _, err := svc.StartSimulation(t.Context(), "", "org", q, map[string]string{"order_number": "001452"})
		if err != nil {
			t.Fatal(err)
		}
		var limited application.SimulationState
		for i := range 3 {
			limited, err = svc.SendSimulationEvent(t.Context(), "", "org", start.ID, application.SimulationEvent{
				ID: fmt.Sprintf("clarify-%d", i), Position: uint32(i), Kind: "text", Text: "не знаю",
			})
			if err != nil {
				t.Fatal(err)
			}
		}
		if limited.Outcome != "max_clarifications" || limited.Result != nil || limited.Debug == nil {
			t.Fatal(limited)
		}
		if limited.Debug.Source != "rule" || limited.Debug.Intent != "unknown" ||
			len(limited.Debug.Errors) != 1 || limited.Debug.Errors[0].Code != "max_clarifications" ||
			limited.Debug.Path[len(limited.Debug.Path)-1].Outcome != "max_clarifications" {
			t.Fatal(limited.Debug)
		}
	})
}

func TestSimulationDebugRepeatWithoutBranch(t *testing.T) {
	db, q := simulationStore()
	svc := tickingService(db)
	start, _, err := svc.StartSimulation(t.Context(), "", "org", q, map[string]string{"order_number": "001452"})
	if err != nil {
		t.Fatal(err)
	}
	when, err := svc.SendSimulationEvent(t.Context(), "", "org", start.ID, application.SimulationEvent{ID: "yes", Kind: "text", Text: "да"})
	if err != nil {
		t.Fatal(err)
	}
	if when.Debug == nil || when.Debug.CurrentStep != "when" {
		t.Fatal(when)
	}
	requested, err := svc.SendSimulationEvent(t.Context(), "", "org", start.ID, application.SimulationEvent{ID: "repeat", Position: 1, Kind: "repeat"})
	if err != nil || requested.Debug == nil {
		t.Fatal(requested, err)
	}
	if requested.Debug.Intent != "unknown" || requested.Debug.Source != "rule" ||
		requested.Debug.Path[len(requested.Debug.Path)-1].Intent != "unknown" ||
		requested.Debug.Path[len(requested.Debug.Path)-1].Source != "rule" {
		t.Fatal("repeat without branch must show the unknown fallback", requested.Debug)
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
		db.limitErr = application.Incompatibility("Лимит")
		if _, err := svc.SendSimulationEvent(t.Context(), "", "org", start.ID, e); err != db.limitErr || calls != 0 {
			t.Fatal(err, calls)
		}
		db.limitErr = nil
		for range 2 {
			state, err := svc.SendSimulationEvent(t.Context(), "", "org", start.ID, e)
			if err != nil || state.Text != tc.want || state.ModelFailed != tc.failed || state.Position != 1 || calls != 1 || db.tokens != 12 || tc.failed && state.Intent != "unknown" {
				t.Fatal(state, err, calls)
			}
			wantSource := "model"
			if tc.failed {
				wantSource = "model_failed"
			}
			if state.Debug == nil || state.Debug.Source != wantSource {
				t.Fatal("decision source", state.Debug)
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

func TestSimulationLifecycle(t *testing.T) {
	db, q := simulationStore()
	svc := db.Service()
	now := time.Unix(10000, 0)
	svc.Now = func() time.Time { return now }
	ctx := t.Context()
	start := func(value string) application.SimulationState {
		t.Helper()
		state, problem, err := svc.StartSimulation(ctx, "", "org", q, map[string]string{"order_number": value})
		if err != nil || problem != nil {
			t.Fatal(problem, err)
		}
		return state
	}
	first := start("123")
	db.snapshot.Scenario.Graph = json.RawMessage(strings.Replace(deliveryGraph, "заказ", "доставка", 1))
	if next := start("456"); next.Text != "Алиса: доставка 456?" {
		t.Fatal(next)
	}
	now = now.Add(29 * time.Minute)
	event := application.SimulationEvent{ID: "repeat", Kind: "repeat"}
	send := func(e application.SimulationEvent) (application.SimulationState, error) {
		return svc.SendSimulationEvent(ctx, "", "org", first.ID, e)
	}
	initial, err := send(application.SimulationEvent{ID: "future", Position: 1, Kind: "repeat"})
	if !errors.Is(err, application.ErrEventConflict) || initial.ID != first.ID || initial.Text != first.Text || initial.Position != 0 {
		t.Fatal(initial, err)
	}
	state, err := send(event)
	if err != nil || state.Text != first.Text {
		t.Fatal(state, err)
	}
	now = now.Add(29 * time.Minute)
	conflict, err := send(application.SimulationEvent{ID: "other", Kind: "silence"})
	if !errors.Is(err, application.ErrEventConflict) || conflict.Position != 1 || conflict.Text != state.Text {
		t.Fatal(conflict, err)
	}
	db.simulations["viewer/"+first.ID] = db.simulations["org/"+first.ID]
	if err := svc.StopSimulation(ctx, "", "viewer", first.ID); !errors.Is(err, identity.ErrForbidden) {
		t.Fatal(err)
	}
	now = now.Add(time.Minute)
	if _, err := send(event); !errors.Is(err, application.ErrNotFound) {
		t.Fatal("expired receipt", err)
	}
	if err := svc.StopSimulation(ctx, "", "org", first.ID); !errors.Is(err, application.ErrNotFound) {
		t.Fatal("expired stop", err)
	}
}
