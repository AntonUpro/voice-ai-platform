package telephony_test

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"math"
	"net"
	"testing"
	"time"

	"github.com/AntonUpro/voice-ai-platform/internal/dialogue"
	"github.com/AntonUpro/voice-ai-platform/services/voice-gateway/internal/session"
)

// Synthetic PCM16LE mono, 20 ms at 8 kHz.
func tone(hz float64) []byte {
	b := make([]byte, 320)
	for i := range 160 {
		sample := int16(8000 * math.Sin(2*math.Pi*hz*float64(i)/8000))
		binary.LittleEndian.PutUint16(b[2*i:], uint16(sample))
	}
	return b
}

type message struct {
	Event string
	PCM   []byte `json:",omitempty"`
}

// Only used with the scripted peer below. The socket deadline bounds all I/O.
type testStream struct {
	net.Conn
	in  *json.Decoder
	out *json.Encoder
	ack chan string
}

func (s *testStream) Read(ctx context.Context) ([]byte, error) {
	for {
		var m message
		if err := s.in.Decode(&m); err != nil {
			return nil, err
		}
		if m.Event == "audio" {
			return m.PCM, nil
		}
		select {
		case s.ack <- m.Event:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
}

func (s *testStream) Write(_ context.Context, b []byte) error {
	return s.out.Encode(message{"audio", b})
}

func (s *testStream) request(ctx context.Context, event, want string) error {
	if err := s.out.Encode(message{Event: event}); err != nil {
		return err
	}
	select {
	case got := <-s.ack:
		if got != want {
			return fmt.Errorf("%s: got %s, want %s", event, got, want)
		}
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (s *testStream) Clear(ctx context.Context) error { return s.request(ctx, "clear", "cleared") }
func (s *testStream) Drain(ctx context.Context) error { return s.request(ctx, "drain", "played") }

func TestLocalDialer(t *testing.T) {
	listener, err := net.ListenTCP("tcp4", &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	deadline := time.Now().Add(5 * time.Second)
	if err := listener.SetDeadline(deadline); err != nil {
		t.Fatal(err)
	}
	peer, err := net.DialTimeout("tcp4", listener.Addr().String(), time.Until(deadline))
	if err != nil {
		t.Fatal(err)
	}
	defer peer.Close()
	conn, err := listener.Accept()
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if conn.RemoteAddr().String() != peer.LocalAddr().String() {
		t.Fatal("unexpected local peer")
	}
	for _, c := range []net.Conn{peer, conn} {
		if err := c.SetDeadline(deadline); err != nil {
			t.Fatal(err)
		}
	}
	stream := &testStream{conn, json.NewDecoder(conn), json.NewEncoder(conn), make(chan string)}
	question, answer, reply := tone(400), tone(600), tone(800)
	s := session.Session{
		Listen: func(ctx context.Context, read session.Read, report session.Report) error {
			b, err := read(ctx)
			if err != nil {
				return err
			}
			if !bytes.Equal(b, answer) {
				return fmt.Errorf("unexpected subscriber audio")
			}
			if err := report(session.Speech{ID: 1, Text: "да", Final: true}); err != nil {
				return err
			}
			_, err = read(ctx) // Keep routing playback acknowledgements.
			return err
		},
		Speak: func(ctx context.Context, text string, send session.Send) error {
			switch text {
			case "Подтверждаете заказ?":
				for range 5 {
					if err := send(question); err != nil {
						return err
					}
				}
				<-ctx.Done() // The caller interrupts an unfinished synthesis.
				return ctx.Err()
			case "Ответ принят":
				return send(reply)
			default:
				return fmt.Errorf("unexpected prompt %q", text)
			}
		},
	}
	ctx, cancel := context.WithDeadline(t.Context(), deadline)
	defer cancel()
	done := make(chan error, 1)
	go func() {
		result, err := s.Run(ctx, stream)
		if err == nil && result.Intent != dialogue.Yes {
			err = fmt.Errorf("unexpected intent %v", result.Intent)
		}
		done <- err
	}()
	in, out := json.NewDecoder(peer), json.NewEncoder(peer)
	receive := func(event string) []byte {
		t.Helper()
		var m message
		if err := in.Decode(&m); err != nil {
			t.Fatal(err)
		}
		if m.Event != event {
			t.Fatalf("received %q, want %q", m.Event, event)
		}
		return m.PCM
	}
	send := func(m message) {
		t.Helper()
		if err := out.Encode(m); err != nil {
			t.Fatal(err)
		}
	}
	// Advance the virtual speaker explicitly, independent of OS scheduling.
	var queue [][]byte
	for range 5 {
		frame := receive("audio")
		if !bytes.Equal(frame, question) {
			t.Fatal("wrong question frame")
		}
		queue = append(queue, frame)
	}
	queue = queue[1:]
	start := time.Now()
	send(message{"audio", answer})
	receive("clear")
	t.Logf("subscriber audio to clear command: %v; discarded %d queued frames", time.Since(start), len(queue))
	queue = nil
	send(message{Event: "cleared"})
	queue = append(queue, receive("audio"))
	receive("drain")
	if len(queue) != 1 || !bytes.Equal(queue[0], reply) {
		t.Fatal("stale or missing reply")
	}
	send(message{Event: "played"})
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}
