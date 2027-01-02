package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http/httptest"
	"os"
	"reflect"
	"slices"
	"testing"
	"testing/synctest"

	"github.com/AntonUpro/voice-ai-platform/internal/dialogue"
	"github.com/AntonUpro/voice-ai-platform/services/voice-gateway/internal/session"
)

const (
	orderQuestion    = "Здравствуйте, Ирина! Подтверждаете заказ №1452 на сумму 3500 рублей?"
	deliveryQuestion = "Подходит доставка завтра?"
	rescheduleReply  = "Понял, завтра неудобно."
)

type exampleRequest struct {
	Scenario  json.RawMessage   `json:"scenario"`
	Variables map[string]string `json:"variables"`
	Events    []simulationEvent `json:"events"`
}

func deliveryExample(t *testing.T) exampleRequest {
	t.Helper()
	data, err := os.ReadFile("example.json")
	if err != nil {
		t.Fatal(err)
	}
	var input exampleRequest
	if err := json.Unmarshal(data, &input); err != nil {
		t.Fatal(err)
	}
	return input
}

func TestDialogueParity(t *testing.T) {
	const (
		clarify    = "Уточните, пожалуйста, да или нет?"
		unresolved = "Не удалось уточнить ответ."
		loop       = `{"start_node":"ask","max_steps":3,"max_clarifications":1,"nodes":{
 "ask":{"type":"question","text":"Ещё?","transitions":{"yes":"ask","repeat":"ask","no":"end","unknown":"end"}},
 "end":{"type":"finish","text":"Конец"}}}`
	)
	text := func(s string) simulationEvent { return simulationEvent{Type: "text", Text: s} }
	yes, no, maybe, repeat := text("да"), text("нет"), text("не знаю"), text("повторите")
	silence := simulationEvent{Type: "silence"}
	example := deliveryExample(t)
	for _, tc := range []struct {
		name   string
		loop   bool
		events []simulationEvent
		want   simulation
	}{
		{"decline", false, []simulationEvent{no}, simulation{Replies: []string{orderQuestion, "Понял, вы не подтверждаете заказ."}, Intent: "no", Node: "declined", Outcome: "finish", Result: &dialogue.Result{Code: "order_declined", Name: "Отказ от заказа"}}},
		{"delivery", false, []simulationEvent{yes, no}, simulation{Replies: []string{orderQuestion, deliveryQuestion, rescheduleReply}, Intent: "no", Node: "reschedule", Outcome: "finish", Result: &dialogue.Result{Code: "delivery_change", Name: "Перенос доставки"}}},
		{"clarify", false, []simulationEvent{maybe, yes, yes}, simulation{Replies: []string{orderQuestion, clarify, deliveryQuestion, "Спасибо за ответ!"}, Intent: "yes", Node: "agreed", Outcome: "finish", Result: &dialogue.Result{Code: "customer_agreed", Name: "Согласие абонента"}}},
		{"unresolved", false, []simulationEvent{maybe, maybe}, simulation{Replies: []string{orderQuestion, clarify, unresolved}, Intent: "unknown", Node: "unresolved", Outcome: "finish", Result: &dialogue.Result{Code: "no_decision", Name: "Нет решения"}}},
		{"silence", false, []simulationEvent{silence}, simulation{Replies: []string{orderQuestion, unresolved}, Intent: "unknown", Node: "unresolved", Outcome: "finish", Result: &dialogue.Result{Code: "no_decision", Name: "Нет решения"}}},
		{"timeout", false, []simulationEvent{yes, silence}, simulation{Replies: []string{orderQuestion, deliveryQuestion}, Node: "delivery", Reason: "silence"}},
		{"repeat", true, []simulationEvent{repeat, repeat}, simulation{Replies: []string{"Ещё?", "Ещё?", unresolved}, Intent: "unknown", Outcome: "max_clarifications"}},
		{"steps", true, []simulationEvent{yes, yes, yes}, simulation{Replies: []string{"Ещё?", "Ещё?", "Ещё?", unresolved}, Intent: "unknown", Outcome: "max_steps"}},
	} {
		for _, mode := range []string{"scripted", "hybrid"} {
			t.Run(mode+"/"+tc.name, func(t *testing.T) {
				input := example
				if tc.loop {
					input = exampleRequest{Scenario: json.RawMessage(loop)}
				}
				var graph map[string]json.RawMessage
				if err := json.Unmarshal(input.Scenario, &graph); err != nil {
					t.Fatal(err)
				}
				graph["mode"], _ = json.Marshal(mode)
				input.Scenario, _ = json.Marshal(graph)
				input.Events = slices.Clone(tc.events)
				var predictions []string
				if mode == "hybrid" {
					for i, e := range input.Events {
						if e == yes {
							input.Events[i] = text("конечно")
						}
						if e == yes || e == maybe {
							predictions = append(predictions, input.Events[i].Text)
						}
					}
				}
				t.Run("http", func(t *testing.T) { checkConversation(t, input, tc.want, predictions, runSimulation) })
				t.Run("session", func(t *testing.T) {
					synctest.Test(t, func(t *testing.T) { checkConversation(t, input, tc.want, predictions, runConversation) })
				})
			})
		}
	}
}

func checkConversation(t *testing.T, input exampleRequest, want simulation, predictions []string, run func(*testing.T, exampleRequest, classifier) simulation) {
	t.Helper()
	var calls []string
	model := func(_ context.Context, _ dialogue.Question, s string) (dialogue.Intent, error) {
		calls = append(calls, s)
		if s == "конечно" {
			return dialogue.Yes, nil
		}
		return dialogue.Unknown, nil
	}
	got := run(t, input, model)
	if !reflect.DeepEqual(got, want) || !slices.Equal(calls, predictions) {
		t.Fatalf("got %+v, model %q; want %+v, model %q", got, calls, want, predictions)
	}
}

func runSimulation(t *testing.T, input exampleRequest, model classifier) simulation {
	var got simulation
	body, err := json.Marshal(input)
	if err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	routes(model).ServeHTTP(rec, httptest.NewRequest("POST", "/simulate", bytes.NewReader(body)))
	if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &got) != nil {
		t.Fatal(rec.Code, rec.Body)
	}
	return got
}

type framePhone struct {
	input   chan []byte
	replies []string
}

func (p *framePhone) Read(ctx context.Context) ([]byte, error) {
	select {
	case frame := <-p.input:
		return frame, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}
func (p *framePhone) Write(_ context.Context, b []byte) error {
	p.replies = append(p.replies, string(bytes.TrimRight(b, "\x00")))
	return nil
}
func (*framePhone) Drain(context.Context) error { return nil }
func (*framePhone) Clear(context.Context) error { return errors.New("unexpected interruption") }
func (*framePhone) Close() error                { return nil }

func runConversation(t *testing.T, input exampleRequest, model classifier) simulation {
	scenario, err := dialogue.Load(input.Scenario, input.Variables)
	if err != nil {
		t.Fatal(err)
	}
	phone := &framePhone{input: make(chan []byte, 1)}
	var callers, want []string
	events := input.Events
	s := frameSession()
	s.Scenario = scenario
	s.Classify = model
	s.OnTurn = func(turn session.Turn) error {
		if !turn.Agent {
			callers = append(callers, turn.Text)
		}
		return nil
	}
	s.OnQuestion = func() {
		if len(events) == 0 {
			return
		}
		e := events[0]
		events = events[1:]
		// Silence leaves the real session timer running under synctest.
		if e.Type == "text" {
			want = append(want, e.Text)
			phone.input <- transcriptFrame(e.Text)
		}
	}
	result, err := s.Run(t.Context(), phone)
	got := simulation{Replies: phone.replies, Node: result.Node, Intent: result.Intent, Outcome: result.Outcome, Result: result.BusinessResult, ModelFailed: result.ModelFailed}
	if errors.Is(err, session.ErrSilence) {
		got.Reason = "silence"
	} else if err != nil {
		t.Fatal(err)
	}
	if len(events) != 0 || !slices.Equal(callers, want) {
		t.Fatalf("caller turns %q, want %q, remaining %v", callers, want, events)
	}
	return got
}

// Tests encode one short transcript in a 320-byte frame instead of synthesizing speech.
func transcriptFrame(text string) []byte {
	frame := make([]byte, 320)
	copy(frame, text)
	return frame
}

func frameSession() session.Session {
	return session.Session{
		Speak: func(_ context.Context, text string, send session.Send) error {
			return send(transcriptFrame(text))
		},
		Listen: func(ctx context.Context, read session.Read, report session.Report) error {
			for id := uint64(1); ; id++ {
				frame, err := read(ctx)
				if err != nil {
					return err
				}
				final := session.Speech{ID: id, Text: string(bytes.TrimRight(frame, "\x00")), Final: true}
				// Replay each final with the same ID to check deduplication.
				for range 2 {
					if err := report(final); err != nil {
						return err
					}
				}
			}
		},
	}
}

// TestCabinetParity replays the real REST responses captured on the isolated Identity stand.
func TestCabinetParity(t *testing.T) {
	path := os.Getenv("CABINET_PARITY_FILE")
	if path == "" {
		t.Skip("requires mise run identity-acceptance")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct {
		Name  string
		Input exampleRequest
		Want  simulation
	}
	if err := json.Unmarshal(data, &cases); err != nil {
		t.Fatal(err)
	}
	if len(cases) == 0 {
		t.Fatal("no cabinet conversations")
	}
	model := func(_ context.Context, _ dialogue.Question, text string) (dialogue.Intent, error) {
		if text == "Заберу обязательно" {
			return dialogue.Yes, nil
		}
		return dialogue.Unknown, errors.New("classifier unavailable")
	}
	for _, tc := range cases {
		t.Run(tc.Name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				got := runConversation(t, tc.Input, model)
				if !reflect.DeepEqual(got, tc.Want) {
					t.Fatalf("Session.Run %+v, cabinet %+v", got, tc.Want)
				}
			})
		})
	}
}
