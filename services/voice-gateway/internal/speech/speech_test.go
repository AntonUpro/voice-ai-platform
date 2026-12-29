package speech_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
	"time"

	"github.com/AntonUpro/voice-ai-platform/services/voice-gateway/internal/session"
	"github.com/AntonUpro/voice-ai-platform/services/voice-gateway/internal/speech"
	"github.com/gorilla/websocket"
)

func TestConversation(t *testing.T) {
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/tts":
			w.Write(make([]byte, 1920*2))
		case "/ws/stt":
			ws, err := new(websocket.Upgrader).Upgrade(w, r, nil)
			if err != nil {
				t.Error(err)
				return
			}
			defer ws.Close()
			ws.SetReadDeadline(time.Now().Add(3 * time.Second))
			total := 0
			for {
				kind, b, err := ws.ReadMessage()
				if err != nil {
					t.Error(err)
					return
				}
				if kind == websocket.TextMessage {
					var end struct{ Type string }
					if json.Unmarshal(b, &end) != nil || end.Type != "end" || total != 45*640 {
						t.Error("bad end", total)
					}
					ws.WriteJSON(map[string]string{"type": "final", "text": "да"})
					ws.WriteJSON(map[string]string{"type": "final", "text": "нет"})
					ws.WriteJSON(map[string]string{"type": "partial", "text": "поздно"})
					return
				}
				if total == 0 {
					if len(b) < 4 || string(b[:4]) != "\x00\x08\x00\x08" {
						t.Error("invalid upsampling")
					}
					ws.WriteJSON(map[string]string{"type": "partial", "text": "д"})
				}
				total += len(b)
			}
		default:
			t.Error(r.URL.Path)
		}
	}))
	defer api.Close()
	c := speech.New(api.URL)
	n := 0
	if err := c.Speak(t.Context(), "вопрос", func(b []byte) error {
		if len(b) != 320 {
			t.Fatal(len(b))
		}
		n++
		return nil
	}); err != nil || n != 2 {
		t.Fatal(n, err)
	}
	var events []session.Speech
	i := 0
	err := c.Listen(t.Context(), func(ctx context.Context) ([]byte, error) {
		i++
		if i > 90 {
			return nil, io.EOF
		}
		b := make([]byte, 320)
		if (i-1)%45 < 15 {
			for j := 1; j < len(b); j += 2 {
				b[j] = 8
			}
		}
		return b, nil
	}, func(e session.Speech) error { events = append(events, e); return nil })
	want := []session.Speech{
		{ID: 1}, {ID: 1, Text: "д"}, {ID: 1, Text: "да", Final: true},
		{ID: 2}, {ID: 2, Text: "д"}, {ID: 2, Text: "да", Final: true},
	}
	if err != io.EOF || !slices.Equal(events, want) {
		t.Fatal(events, err)
	}
}

func TestSpeechErrors(t *testing.T) {
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "unavailable", http.StatusServiceUnavailable)
	}))
	defer api.Close()
	c := speech.New(api.URL)
	send := func([]byte) error { t.Fatal("unexpected audio"); return nil }
	if err := c.Speak(t.Context(), "вопрос", send); err == nil {
		t.Fatal("missing TTS error")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := c.Speak(ctx, "вопрос", send); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}
