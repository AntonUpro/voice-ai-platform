package main

import (
	"context"
	"encoding/json"
	"net/http/httptest"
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
