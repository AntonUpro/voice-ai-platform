package audiosocket_test

import (
	"context"
	"errors"
	"io"
	"net"
	"testing"
	"testing/synctest"
	"time"

	"github.com/AntonUpro/voice-ai-platform/services/voice-gateway/internal/audiosocket"
)

func TestMedia(t *testing.T) {
	for _, tc := range []struct {
		name  string
		data  []byte
		valid bool
	}{
		{"audio", []byte{3, 0, 1, '5', 16, 0, 2, 1, 2}, true},
		{"oversize", []byte{16, 255, 255}, false},
		{"odd", []byte{16, 0, 1, 1}, false},
		{"truncated", []byte{16, 0, 2, 1}, false},
		{"wrong-type", []byte{17, 0, 2, 1, 2}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, p := net.Pipe()
			defer c.Close()
			defer p.Close()
			c.SetDeadline(time.Now().Add(time.Second))
			go func() {
				defer p.Close()
				p.Write(append(append([]byte{1, 0, 16}, make([]byte, 16)...), tc.data...))
				if tc.valid {
					var b [323]byte
					if _, err := io.ReadFull(p, b[:]); err != nil || b[0] != 16 || b[1] != 1 || b[2] != 64 {
						t.Error("wrong outbound frame", err)
					}
				}
			}()
			m, err := audiosocket.Open(c)
			if err != nil {
				t.Fatal(err)
			}
			defer m.Close()
			b, err := m.Read(t.Context())
			if !tc.valid {
				if err == nil {
					t.Fatal("accepted invalid frame")
				}
				return
			}
			if err != nil || string(b) != "\x01\x02" {
				t.Fatal(b, err)
			}
			if err := m.Write(t.Context(), make([]byte, 320)); err != nil {
				t.Fatal(err)
			}
			if _, err := m.Read(t.Context()); err != io.EOF {
				t.Fatal(err)
			}
			ctx, cancel := context.WithCancel(t.Context())
			cancel()
			if m.Write(ctx, make([]byte, 320)) == nil {
				t.Fatal("accepted cancelled write")
			}
		})
	}
}

func TestCloseSignalsHangup(t *testing.T) {
	c, p := net.Pipe()
	defer p.Close()
	defer c.Close()
	p.SetDeadline(time.Now().Add(time.Second))
	go func() {
		p.Write(append([]byte{1, 0, 16}, make([]byte, 16)...))
	}()
	m, err := audiosocket.Open(c)
	if err != nil {
		t.Fatal(err)
	}
	closed := make(chan error, 1)
	go func() { closed <- m.Close() }()
	var end [3]byte
	if _, err := io.ReadFull(p, end[:]); err != nil || end != [3]byte{} {
		t.Fatal("missing hangup packet", end, err)
	}
	if err := <-closed; err != nil {
		t.Fatal(err)
	}
}

func TestCancelMediaRead(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		c, p := net.Pipe()
		defer c.Close()
		defer p.Close()
		m := &audiosocket.Media{Conn: c}
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		done := make(chan error, 1)
		go func() { _, err := m.Read(ctx); done <- err }()
		synctest.Wait()
		cancel()
		synctest.Wait()
		select {
		case err := <-done:
			if !errors.Is(err, context.Canceled) {
				t.Fatal(err)
			}
		default:
			t.Fatal("ASR cancellation did not release Read")
		}
	})
}
