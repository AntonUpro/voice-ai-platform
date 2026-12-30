package main

import (
	"bytes"
	"context"
	"encoding/json"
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
			h := routes(func(_ context.Context, input string) (dialogue.Intent, error) {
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
		{`{"scenario":` + graph + `,"variables":{"name":"Ира","id":"7"},"answers":["да","да","нет"]}`, 200, `{"replies":["Здравствуйте, Ира! Заказ 7?","Заказ 7?","Заказ 7?","Спасибо!"],"intent":"no","node":"end"}`},
		{`{"scenario":` + graph + `,"variables":{"name":"Ира","id":"7"},"answers":["хм"]}`, 200, `{"replies":["Здравствуйте, Ира! Заказ 7?","Спасибо!"],"intent":"unknown","node":"end"}`},
		{`{"scenario":` + graph + `,"answers":["да"]}`, 400, ""},
		{`{"scenario":{},"answers":["да"]}`, 400, ""},
	} {
		rec := httptest.NewRecorder()
		routes(func(context.Context, string) (dialogue.Intent, error) { return dialogue.Yes, nil }).ServeHTTP(rec, httptest.NewRequest("POST", "/simulate", strings.NewReader(tc.body)))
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
	var input map[string]any
	if err := json.Unmarshal(data, &input); err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		preview bool
		want    dialogue.Intent
		lines   int
	}{{false, dialogue.No, 4}, {true, "", 1}} {
		if test.preview {
			delete(input, "answers")
			data, err = json.Marshal(input)
			if err != nil {
				t.Fatal(err)
			}
		}
		rec := httptest.NewRecorder()
		routes(nil).ServeHTTP(rec, httptest.NewRequest("POST", "/simulate", bytes.NewReader(data)))
		var result simulation
		if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &result) != nil || result.Intent != test.want || len(result.Replies) != test.lines || result.Replies[0] != "Здравствуйте, Ирина! Подтверждаете заказ №1452 на сумму 3500 рублей?" {
			t.Fatal(rec.Code, rec.Body)
		}
		if test.preview && result.Node != "order" || !test.preview && (result.Node != "reschedule" || result.Replies[3] != "Понял, завтра неудобно.") {
			t.Fatal(result)
		}
	}
}
