package speech_test

import (
	"context"
	"encoding/binary"
	"errors"
	"github.com/AntonUpro/voice-ai-platform/services/voice-gateway/internal/session"
	"github.com/AntonUpro/voice-ai-platform/services/voice-gateway/internal/speech"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestConversation(t *testing.T) {
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/tts":
			w.Write(make([]byte, 1920*2))
		case "/stt":
			f, _, err := r.FormFile("file")
			if err != nil {
				t.Error(err)
				return
			}
			defer f.Close()
			b, _ := io.ReadAll(f)
			if len(b) < 44 || string(b[:4]) != "RIFF" || binary.LittleEndian.Uint32(b[24:]) != 16000 || int(binary.LittleEndian.Uint32(b[40:])) != len(b)-44 {
				t.Error("invalid WAV")
			}
			io.WriteString(w, `{"text":"да"}`)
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
		if i > 60 {
			return nil, io.EOF
		}
		b := make([]byte, 320)
		if i <= 15 {
			for j := 1; j < len(b); j += 2 {
				b[j] = 8
			}
		}
		return b, nil
	}, func(e session.Speech) error { events = append(events, e); return nil })
	if err != io.EOF || len(events) != 2 || events[0].Final || events[0].ID != events[1].ID || !events[1].Final || events[1].Text != "да" {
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
