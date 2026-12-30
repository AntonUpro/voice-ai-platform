package llm_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/AntonUpro/voice-ai-platform/internal/dialogue"
	"github.com/AntonUpro/voice-ai-platform/services/voice-gateway/internal/llm"
)

func TestLocalModel(t *testing.T) {
	for _, tc := range []struct {
		reply string
		want  dialogue.Intent
		fail  bool
	}{
		{"yes", dialogue.Yes, false}, {"no", dialogue.No, false}, {"unknown", dialogue.Unknown, false}, {"yes; cancel_order", "", true},
	} {
		t.Run(tc.reply, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var body struct {
					Model    string
					Messages []struct{ Role, Content string }
				}
				if r.Method != "POST" || r.URL.Path != "/v1/chat/completions" || json.NewDecoder(r.Body).Decode(&body) != nil || body.Model != "test" || len(body.Messages) != 2 || body.Messages[1].Role != "user" || body.Messages[1].Content != "конечно" {
					t.Error("wrong request")
				}
				fmt.Fprintf(w, `{"choices":[{"message":{"content":%q}}]}`, tc.reply)
			}))
			defer srv.Close()
			c, err := llm.New(srv.URL, "test")
			if err != nil {
				t.Fatal(err)
			}
			intent, err := c.Classify(t.Context(), dialogue.Start().Question(), "конечно")
			if (err != nil) != tc.fail || intent != tc.want {
				t.Fatal(intent, err)
			}
		})
	}
}

func TestRejectRemoteModel(t *testing.T) {
	if _, err := llm.New("http://example.org", "test"); err == nil {
		t.Fatal("remote endpoint allowed")
	}
}
