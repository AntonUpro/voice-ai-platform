package main

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/AntonUpro/voice-ai-platform/internal/dialogue"
)

func TestSimulationEvents(t *testing.T) {
	const graph = `"scenario":{"start_node":"ask","mode":"hybrid","max_clarifications":2,"nodes":{
 "ask":{"type":"question","text":"Заказ?","transitions":{"yes":"ok","no":"end","unknown":"end","repeat":"ask","silence":"again"}},
 "again":{"type":"question","text":"Алло?","transitions":{"yes":"ok","no":"end","unknown":"end"}},
 "ok":{"type":"finish","text":"Спасибо"},
 "end":{"type":"finish","text":"Завершаю"}}}`
	const silence = `{"type":"silence"}`
	const repeat = `{"type":"text","text":"Повторите, пожалуйста!"}`
	const yes = `{"type":"text","text":"да"}`
	for _, tc := range []struct {
		name, body           string
		replies              []string
		node, intent, reason string
	}{
		{"ordered", `{` + graph + `,"events":[` + repeat + `,` + silence + `,` + yes + `]}`, []string{"Заказ?", "Заказ?", "Алло?", "Спасибо"}, "ok", "yes", ""},
		{"preview", `{` + graph + `,"events":[` + silence + `]}`, []string{"Заказ?", "Алло?"}, "again", "", ""},
		{"timeout", `{` + graph + `,"events":[` + silence + `,` + silence + `]}`, []string{"Заказ?", "Алло?"}, "again", "", "silence"},
		{"default silence", `{"events":[` + silence + `]}`, []string{"Подтверждаете заказ?"}, "", "", "silence"},
		{"repeat unavailable", `{"answers":["Повторите"]}`, []string{"Подтверждаете заказ?", "Уточните, пожалуйста, да или нет?"}, "", "", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				start := time.Now()
				rec := httptest.NewRecorder()
				routes(func(context.Context, dialogue.Question, string) (dialogue.Intent, error) {
					t.Error("unexpected model request")
					return dialogue.Yes, nil
				}).ServeHTTP(rec, httptest.NewRequest("POST", "/simulate", strings.NewReader(tc.body)))
				var got struct {
					Replies              []string
					Node, Intent, Reason string
				}
				if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &got) != nil || !slices.Equal(got.Replies, tc.replies) || got.Node != tc.node || got.Intent != tc.intent || got.Reason != tc.reason || time.Since(start) != 0 {
					t.Fatalf("status %d after %v: %s", rec.Code, time.Since(start), rec.Body)
				}
			})
		})
	}
}

func TestInvalidSimulationEvents(t *testing.T) {
	for _, body := range []string{
		`{"answers":["да"],"events":[]}`,
		`{"answers":null,"events":[{"type":"silence"}]}`,
		`{"answers":["да"],"events":null}`,
		`{"answers":[],"events":[{"type":"silence"}]}`,
		`{"events":[{"type":"other"}]}`,
		`{"events":[{"type":"text","text":"   "}]}`,
		`{"events":[{"type":"silence","text":"да"}]}`,
		`{"events":[{"type":"text","text":"да"},{"type":"text"}]}`,
	} {
		rec := httptest.NewRecorder()
		routes(nil).ServeHTTP(rec, httptest.NewRequest("POST", "/simulate", strings.NewReader(body)))
		if rec.Code != 400 {
			t.Errorf("%s: %d", body, rec.Code)
		}
	}
}
