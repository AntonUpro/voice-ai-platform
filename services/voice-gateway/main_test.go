package main

import (
	"bytes"
	"context"
	"encoding/json"
	"maps"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/AntonUpro/voice-ai-platform/internal/dialogue"
)

func TestSimulation(t *testing.T) {
	for _, tc := range []struct {
		body   string
		status int
		want   dialogue.Intent
		lines  int
	}{
		{`{"answers":["да"]}`, 200, dialogue.Yes, 2},
		{`{"answers":["не знаю","нет"]}`, 200, dialogue.No, 3},
		{`{"answers":["хм","что?"]}`, 200, dialogue.Unknown, 3},
		{`{"answers":["конечно"]}`, 200, dialogue.Yes, 2},
		{`{"answers":["хм"]}`, 200, "", 2},
		{`{}`, 400, "", 0},
		{`{"answers":["да"]}{}`, 400, "", 0},
	} {
		t.Run(tc.body, func(t *testing.T) {
			h := routes(func(_ context.Context, _ dialogue.Question, input string) (dialogue.Intent, error) {
				if input == "конечно" {
					return dialogue.Yes, nil
				}
				return dialogue.Unknown, nil
			})
			req := httptest.NewRequest("POST", "/simulate", strings.NewReader(tc.body))
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			if rec.Code != tc.status {
				t.Fatal(rec.Code, rec.Body)
			}
			if tc.status != 200 {
				return
			}
			var result simulation
			if err := json.Unmarshal(rec.Body.Bytes(), &result); err != nil || result.Intent != tc.want || len(result.Replies) != tc.lines {
				t.Fatal(result, err)
			}
		})
	}
}

func TestCustomSimulation(t *testing.T) {
	const graph = `{"start_node":"hello","nodes":{
	"hello":{"type":"message","text":"Здравствуйте, {{name}}!","next":"ask"},
	"ask":{"type":"question","text":"Заказ {{id}}?","transitions":{"yes":"ask","no":"end","unknown":"end"}},
	"end":{"type":"finish","text":"Спасибо!"}}}`
	for _, tc := range []struct {
		body   string
		status int
		want   string
	}{
		{`{"scenario":` + graph + `,"variables":{"name":"Ира","id":"7"},"answers":["да","да","нет"]}`, 200, `{"replies":["Здравствуйте, Ира! Заказ 7?","Заказ 7?","Заказ 7?","Спасибо!"],"intent":"no","node":"end","outcome":"finish"}`},
		{`{"scenario":` + graph + `,"variables":{"name":"Ира","id":"7"},"answers":["хм"]}`, 200, `{"replies":["Здравствуйте, Ира! Заказ 7?","Спасибо!"],"intent":"unknown","node":"end","outcome":"finish"}`},
		{`{"scenario":` + graph + `,"answers":["да"]}`, 400, ""},
		{`{"scenario":{},"answers":["да"]}`, 400, ""},
		{`{"answers":["да"]}`, 200, `{"replies":["Подтверждаете заказ?","Ответ принят"],"intent":"yes"}`},
	} {
		rec := httptest.NewRecorder()
		routes(func(context.Context, dialogue.Question, string) (dialogue.Intent, error) { return dialogue.Yes, nil }).ServeHTTP(rec, httptest.NewRequest("POST", "/simulate", strings.NewReader(tc.body)))
		if rec.Code != tc.status || tc.want != "" && strings.TrimSpace(rec.Body.String()) != tc.want {
			t.Errorf("%d %s", rec.Code, rec.Body)
		}
	}
}

func TestExample(t *testing.T) {
	data, err := os.ReadFile("example.json")
	if err != nil {
		t.Fatal(err)
	}
	var input struct {
		Scenario  map[string]any    `json:"scenario"`
		Variables map[string]string `json:"variables"`
		Answers   []string          `json:"answers,omitempty"`
	}
	if err := json.Unmarshal(data, &input); err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		name    string
		answers []string
		limit   string
		intent  dialogue.Intent
		node    string
		outcome dialogue.Outcome
		lines   int
	}{
		{"example", input.Answers, "", dialogue.No, "reschedule", "finish", 4},
		{"decline", []string{"нет", "да"}, "", dialogue.No, "declined", "finish", 2},
		{"delivery", []string{"да", "нет"}, "", dialogue.No, "reschedule", "finish", 3},
		{"unresolved", []string{"хм", "хм"}, "", dialogue.Unknown, "unresolved", "finish", 3},
		{"steps", []string{"да"}, "max_steps", dialogue.Unknown, "", "max_steps", 2},
		{"clarifications", []string{"хм"}, "max_clarifications", dialogue.Unknown, "", "max_clarifications", 2},
		{"preview", nil, "", "", "order", "", 1},
		{"in progress", []string{"да"}, "", "", "delivery", "", 2},
	} {
		t.Run(test.name, func(t *testing.T) {
			request := input
			request.Answers = test.answers
			if test.limit != "" {
				request.Scenario = maps.Clone(input.Scenario)
				if test.limit == "max_steps" {
					request.Scenario[test.limit] = 2
				} else {
					request.Scenario[test.limit] = 0
				}
			}
			body, err := json.Marshal(request)
			if err != nil {
				t.Fatal(err)
			}
			rec := httptest.NewRecorder()
			routes(nil).ServeHTTP(rec, httptest.NewRequest("POST", "/simulate", bytes.NewReader(body)))
			var result simulation
			if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &result) != nil {
				t.Fatal(rec.Code, rec.Body)
			}
			if result.Intent != test.intent || result.Node != test.node || result.Outcome != test.outcome {
				t.Fatalf("got %+v, want intent=%q node=%q outcome=%q", result, test.intent, test.node, test.outcome)
			}
			if test.node == "reschedule" && (len(result.Replies) == 0 || result.Replies[len(result.Replies)-1] != "Понял, завтра неудобно.") {
				t.Fatal(result.Replies)
			}
			if len(result.Replies) != test.lines || result.Replies[0] != "Здравствуйте, Ирина! Подтверждаете заказ №1452 на сумму 3500 рублей?" {
				t.Fatal(rec.Code, rec.Body)
			}
		})
	}
}

func TestRejectInvalidReplyBeforeSimulation(t *testing.T) {
	const request = `{"answers":["хм"],"variables":{"name":"PRIVATE_VALUE"},"scenario":{
 "mode":"hybrid","start_node":"ask","nodes":{
 "ask":{"type":"question","text":"Заказ?","transitions":{"yes":"end","no":"msg","unknown":"end"}},
 "msg":{"type":"message","text":"{{name}}","next":"ask"},
 "end":{"type":"finish","text":"Спасибо!"}
 }}}`
	called := false
	handler := routes(func(context.Context, dialogue.Question, string) (dialogue.Intent, error) {
		called = true
		return dialogue.Yes, nil
	})
	body := strings.Replace(request, "PRIVATE_VALUE", "private"+strings.Repeat("я", 4092), 1)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest("POST", "/simulate", strings.NewReader(body)))
	if rec.Code != 400 || called || strings.Contains(rec.Body.String(), "private") {
		t.Fatalf("status %d, classifier called %v", rec.Code, called)
	}
}
