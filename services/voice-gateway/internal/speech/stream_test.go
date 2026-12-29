package speech_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/AntonUpro/voice-ai-platform/internal/dialogue"
	"github.com/AntonUpro/voice-ai-platform/services/voice-gateway/internal/session"
	"github.com/AntonUpro/voice-ai-platform/services/voice-gateway/internal/speech"
	"github.com/gorilla/websocket"
)

func voiced() []byte { return bytes.Repeat([]byte{0, 8}, 3*160) }

type phone struct {
	input   chan []byte
	output  chan []byte
	cleared chan struct{}
	closed  bool
}

func (p *phone) Read(ctx context.Context) ([]byte, error) {
	select {
	case b := <-p.input:
		return b, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}
func (p *phone) Write(ctx context.Context, b []byte) error {
	select {
	case p.output <- b:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
func (p *phone) Clear(context.Context) error { close(p.cleared); return nil }
func (p *phone) Drain(ctx context.Context) error {
	select {
	case <-p.cleared:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
func (p *phone) Close() error { p.closed = true; return nil }

func TestSessionWithSpeech(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	var replies atomic.Int32
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/tts":
			var req struct{ Text, Format string }
			if json.NewDecoder(r.Body).Decode(&req) != nil || req.Format != "raw" {
				t.Error("invalid TTS request")
			}
			n := replies.Add(1)
			if n == 1 && req.Text != dialogue.Start().Text || n == 2 && req.Text != "Ответ принят" {
				t.Error(req.Text)
			}
			w.Write(bytes.Repeat([]byte{byte(n), 0}, 960))
		case "/ws/stt":
			ws, err := new(websocket.Upgrader).Upgrade(w, r, nil)
			if err != nil {
				t.Error(err)
				return
			}
			defer ws.Close()
			deadline, _ := ctx.Deadline()
			ws.SetReadDeadline(deadline)
			if _, _, err := ws.ReadMessage(); err != nil {
				t.Error(err)
				return
			}
			ws.WriteMessage(websocket.TextMessage, []byte(`{"type":"partial","text":"да"}`))
			for {
				kind, _, err := ws.ReadMessage()
				if err != nil {
					t.Error(err)
					return
				}
				if kind == websocket.TextMessage {
					break
				}
			}
			ws.WriteMessage(websocket.TextMessage, []byte(`{"type":"final","text":"нет"}`))
		default:
			t.Error(r.URL.Path)
		}
	}))
	defer api.Close()
	c := speech.New(api.URL)
	p := &phone{input: make(chan []byte, 2), output: make(chan []byte, 2), cleared: make(chan struct{})}
	partial := make(chan struct{})
	s := session.Session{Speak: c.Speak, Listen: func(ctx context.Context, read session.Read, report session.Report) error {
		return c.Listen(ctx, read, func(e session.Speech) error {
			err := report(e)
			if e.Text == "да" && !e.Final {
				close(partial)
			}
			return err
		})
	}}
	done := make(chan error, 1)
	go func() {
		result, err := s.Run(ctx, p)
		if err == nil && result.Intent != dialogue.No {
			err = errors.New("expected final intent No")
		}
		done <- err
	}()
	frame := func(n byte) {
		t.Helper()
		select {
		case b := <-p.output:
			if !bytes.Equal(b, bytes.Repeat([]byte{n, 0}, 160)) {
				t.Fatal("wrong PCM")
			}
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		}
	}
	frame(1)
	p.input <- voiced()
	select {
	case <-partial:
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	select {
	case <-p.cleared:
	default:
		t.Fatal("speech did not interrupt question")
	}
	if replies.Load() != 1 {
		t.Fatal("reply before final")
	}
	p.input <- make([]byte, 30*320)
	frame(2)
	if err := <-done; err != nil || !p.closed || replies.Load() != 2 {
		t.Fatal(err, p.closed, replies.Load())
	}
}

func TestStreamStops(t *testing.T) {
	for _, mode := range []string{"refused", "disconnect", "cancel", "premature", "invalid"} {
		t.Run(mode, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
			defer cancel()
			api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if mode == "refused" {
					http.Error(w, "unavailable", 503)
					return
				}
				ws, err := new(websocket.Upgrader).Upgrade(w, r, nil)
				if err != nil {
					t.Error(err)
					return
				}
				defer ws.Close()
				deadline, _ := ctx.Deadline()
				ws.SetReadDeadline(deadline)
				if _, _, err := ws.ReadMessage(); err != nil {
					t.Error(err)
					return
				}
				switch mode {
				case "cancel":
					cancel()
				case "disconnect":
					ws.WriteMessage(websocket.TextMessage, []byte(`{"type":"partial","text":"да"}`))
				case "premature":
					ws.WriteMessage(websocket.TextMessage, []byte(`{"type":"final","text":"да"}`))
				case "invalid":
					ws.WriteMessage(websocket.TextMessage, []byte(`{"type":"other"}`))
				}
			}))
			defer api.Close()
			p := &phone{input: make(chan []byte, 1)}
			p.input <- voiced()
			var events []session.Speech
			err := speech.New(api.URL).Listen(ctx, p.Read, func(e session.Speech) error { events = append(events, e); return nil })
			if err == nil || errors.Is(err, context.DeadlineExceeded) || len(events) == 0 || events[len(events)-1].Final {
				t.Fatal(err, events)
			}
			if mode == "cancel" && !errors.Is(err, context.Canceled) {
				t.Fatal(err)
			}
			if mode == "disconnect" && (len(events) != 2 || events[1].Text != "да") {
				t.Fatal(events)
			}
		})
	}
}

func TestCancelActiveTTS(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.Copy(io.Discard, r.Body)
		cancel()
		select {
		case <-r.Context().Done():
		case <-time.After(3 * time.Second):
			t.Error("TTS still active")
		}
	}))
	defer api.Close()
	err := speech.New(api.URL).Speak(ctx, "вопрос", func([]byte) error { t.Fatal("unexpected audio"); return nil })
	if !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}
