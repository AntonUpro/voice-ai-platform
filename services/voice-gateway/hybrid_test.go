package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/AntonUpro/voice-ai-platform/internal/dialogue"
	"github.com/AntonUpro/voice-ai-platform/services/voice-gateway/internal/llm"
)

func TestHybridQuestions(t *testing.T) {
	const input = `{
 "answers":["всё верно","завтра неудобно"],
 "variables":{"name":"Галина","order_id":"75319","amount":"9274"},
 "scenario":{"mode":"hybrid","start_node":"hi","nodes":{
 "hi":{"type":"message","text":"Привет, {{name}}","next":"order"},
 "order":{"type":"question","text":"Заказ {{order_id}} на {{amount}} рублей верный?","transitions":{"yes":"delivery","no":"end","unknown":"end","repeat":"order","silence":"end"}},
 "delivery":{"type":"question","text":"Удобно завтра, {{name}}?","transitions":{"yes":"end","no":"reschedule","unknown":"end"}},
 "reschedule":{"type":"finish","text":"Перенос"},
 "end":{"type":"finish","text":"Пока"}
 }}}`
	requests := make(chan string, 2)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, err := io.ReadAll(r.Body)
		if err != nil {
			t.Error(err)
			return
		}
		answer := "yes"
		if strings.Contains(string(raw), "завтра неудобно") {
			answer = "no"
		}
		select {
		case requests <- string(raw):
		default:
			t.Error("extra model request")
		}
		fmt.Fprintf(w, `{"choices":[{"message":{"content":%q}}]}`, answer)
	}))
	defer srv.Close()
	client, err := llm.New(srv.URL, "test")
	if err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	routes(client.Classify).ServeHTTP(rec, httptest.NewRequest("POST", "/simulate", strings.NewReader(input)))
	var result simulation
	if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &result) != nil || result.Node != "reschedule" || result.ModelFailed || len(requests) != 2 {
		t.Fatal(rec.Body)
	}
	for i, question := range []string{"Заказ {{order_id}} на {{amount}} рублей верный?", "Удобно завтра, {{name}}?"} {
		raw := <-requests
		for _, secret := range []string{"Галина", "75319", "9274", "Привет", "reschedule", "silence"} {
			if strings.Contains(raw, secret) {
				t.Errorf("request %d leaked data or graph details", i)
			}
		}
		var req struct {
			Messages []struct{ Role, Content string }
		}
		if err := json.Unmarshal([]byte(raw), &req); err != nil || len(req.Messages) != 2 {
			t.Fatal("expected system and caller messages")
		}
		prompt := req.Messages[0].Content
		if !strings.Contains(prompt, question) || strings.Contains(prompt, "repeat") != (i == 0) {
			t.Errorf("wrong question or intents: %s", prompt)
		}
		if i == 1 && (strings.Contains(raw, "всё верно") || strings.Contains(raw, "order_id")) {
			t.Error("previous turn in request")
		}
	}
}

func TestLocalClassification(t *testing.T) {
	unexpected := func(context.Context, dialogue.Question, string) (dialogue.Intent, error) {
		t.Error("unexpected model request")
		return dialogue.Yes, nil
	}
	for _, tc := range []struct {
		body  string
		model classifier
		want  dialogue.Intent
	}{
		{`{"answers":["нет"]}`, unexpected, dialogue.No},
		{`{"answers":["конечно","возможно"]}`, nil, dialogue.Unknown},
		{`{"scenario":{"start_node":"ask","nodes":{
   "ask":{"type":"question","text":"Заказ?","transitions":{"yes":"end","no":"end","unknown":"end"}},
   "end":{"type":"finish","text":"Спасибо"}}},"answers":["конечно"]}`, unexpected, dialogue.Unknown},
	} {
		rec := httptest.NewRecorder()
		routes(tc.model).ServeHTTP(rec, httptest.NewRequest("POST", "/simulate", strings.NewReader(tc.body)))
		var result simulation
		if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &result) != nil || result.Intent != tc.want || result.ModelFailed {
			t.Fatal(rec.Body)
		}
	}
}
