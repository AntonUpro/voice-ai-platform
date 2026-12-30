package session_test

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/AntonUpro/voice-ai-platform/services/voice-gateway/internal/session"
)

// Hold the final reply until the subscriber confirms playback or the session stops.
type lifecyclePhone struct {
	*phone
	blockWrite bool
	final      bool // Only the playback writer accesses final.
	waiting    chan struct{}
	played     chan struct{}
	active     atomic.Int32
}

func (p *lifecyclePhone) Write(ctx context.Context, b []byte) error {
	p.final = string(b) == "Ответ принят"
	if p.final && p.blockWrite {
		p.active.Add(1)
		defer p.active.Add(-1)
		close(p.waiting)
		<-ctx.Done()
		return ctx.Err()
	}
	return p.phone.Write(ctx, b)
}

func (p *lifecyclePhone) Drain(ctx context.Context) error {
	if !p.final {
		return nil
	}
	p.active.Add(1)
	defer p.active.Add(-1)
	close(p.waiting)
	select {
	case <-p.played:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func TestSessionLifecycle(t *testing.T) {
	for _, tc := range []struct {
		name string
		want error
	}{
		{"cancel-read", context.Canceled},
		{"cancel-synthesis", context.Canceled},
		{"disconnect-synthesis", session.ErrDisconnected},
		{"cancel-write", context.Canceled},
		{"cancel-drain", context.Canceled},
		{"confirm-drain", nil},
		{"timeout-drain", context.DeadlineExceeded},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				ctx, cancel := context.WithCancel(t.Context())
				defer cancel()
				p := &lifecyclePhone{
					phone:      newPhone(),
					blockWrite: tc.name == "cancel-write",
					waiting:    make(chan struct{}),
					played:     make(chan struct{}),
				}
				s := voice()
				question := make(chan struct{})
				s.OnQuestion = func() { close(question) }
				listen := s.Listen
				s.Listen = func(ctx context.Context, read session.Read, report session.Report) error {
					p.active.Add(1)
					defer p.active.Add(-1)
					return listen(ctx, read, report)
				}
				synthesis := tc.name == "cancel-synthesis" || tc.name == "disconnect-synthesis"
				stopped := make(chan error, 1)
				s.Speak = func(ctx context.Context, text string, send session.Send) error {
					p.active.Add(1)
					defer p.active.Add(-1)
					if synthesis && text == "Ответ принят" {
						close(p.waiting)
						<-ctx.Done()
						stopped <- ctx.Err()
						return ctx.Err()
					}
					return send([]byte(text))
				}
				done := make(chan error, 1)
				go func() {
					result, err := s.Run(ctx, p)
					if tc.name == "disconnect-synthesis" && (result.Outcome != "finish" || result.Node != "accepted" || result.Intent != "yes") {
						t.Errorf("decision lost on disconnect: %+v", result)
					}
					if n := p.active.Load(); n != 0 {
						t.Errorf("%d operations active after Run", n)
					}
					select {
					case <-p.closed:
					default:
						t.Error("media still open after Run")
					}
					done <- err
				}()
				<-question
				if tc.name != "cancel-read" {
					p.in <- []byte("да")
					<-p.waiting
				}
				synctest.Wait()
				select {
				case err := <-done:
					t.Fatalf("Run returned early: %v", err)
				default:
				}
				start := time.Now()
				switch tc.name {
				case "disconnect-synthesis":
					close(p.in)
				case "confirm-drain":
					close(p.played)
				case "timeout-drain": // Let the playback deadline expire.
				default:
					cancel()
				}
				if err := <-done; !errors.Is(err, tc.want) {
					t.Fatalf("Run returned %v, want %v", err, tc.want)
				}
				if synthesis && !errors.Is(<-stopped, context.Canceled) {
					t.Error("synthesis was not cancelled")
				}
				if tc.name == "timeout-drain" && time.Since(start) != 10*time.Second {
					t.Errorf("playback deadline after %v", time.Since(start))
				}
			})
		})
	}
}
