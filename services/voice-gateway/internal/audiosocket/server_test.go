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
	"github.com/AntonUpro/voice-ai-platform/services/voice-gateway/internal/session"
)

type listener struct {
	connections chan net.Conn
	done        chan struct{}
}

func (l listener) Accept() (net.Conn, error) {
	select {
	case c := <-l.connections:
		return c, nil
	case <-l.done:
		return nil, net.ErrClosed
	}
}

func (l listener) Close() error {
	select {
	case <-l.done:
	default:
		close(l.done)
	}
	return nil
}

func (l listener) Addr() net.Addr { return &net.TCPAddr{} }

func TestAdmissionRequired(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	l := listener{make(chan net.Conn), make(chan struct{})}
	if err := audiosocket.Serve(ctx, l, session.Session{}, nil); err == nil {
		t.Fatal("missing admission accepted")
	}
	if err := audiosocket.ServeLocalDialer(ctx, l, session.Session{}); err == nil {
		t.Fatal("wildcard listener accepted")
	}
}

type history struct{}

func (history) Append(session.Turn) error          { return nil }
func (history) Finish(session.Result, error) error { return nil }
func TestAdmission(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l := listener{make(chan net.Conn), make(chan struct{})}
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		var started int
		s := session.Session{
			Listen: func(ctx context.Context, r session.Read, _ session.Report) error {
				_, err := r(ctx)
				return err
			},
			Speak: func(_ context.Context, _ string, send session.Send) error {
				started++
				return send(make([]byte, 320))
			},
		}
		var ids [][16]byte
		admit := func(ctx context.Context, id [16]byte) (session.History, error) {
			ids = append(ids, id)
			switch id[15] {
			case 1:
				return history{}, nil
			case 2:
				<-ctx.Done()
				return history{}, nil // late approval
			default:
				return nil, errors.New("unknown call")
			}
		}
		done := make(chan error, 1)
		go func() { done <- audiosocket.Serve(ctx, l, s, admit) }()
		connect := func(hello []byte) net.Conn {
			c, p := net.Pipe()
			l.connections <- c
			p.SetDeadline(time.Now().Add(5 * time.Second))
			if _, err := p.Write(hello); err != nil {
				t.Fatal(err)
			}
			return p
		}
		reject := func(p net.Conn) {
			defer p.Close()
			if n, err := p.Read(make([]byte, 1)); n != 0 || err != io.EOF {
				t.Fatalf("expected rejection, got %d bytes, %v", n, err)
			}
			synctest.Wait()
		}
		reject(connect([]byte{1, 0, 16, 42}))
		reject(connect([]byte{1, 0, 15}))
		reject(connect([]byte{16, 0, 16}))
		if len(ids) != 0 {
			t.Fatal("invalid handshake reached admission")
		}
		for i, last := range []byte{0, 2, 1, 1} {
			id := [16]byte{0: 7, 8: 42, 15: last}
			p := connect(append([]byte{1, 0, 16}, id[:]...))
			if last != 1 {
				reject(p)
				if started != 0 {
					t.Fatal("synthesis before admission")
				}
			} else {
				var frame [323]byte
				if _, err := io.ReadFull(p, frame[:]); err != nil || frame[0] != 16 || frame[1] != 1 || frame[2] != 64 {
					t.Fatal("missing audio", err)
				}
				p.Close()
				synctest.Wait()
			}
			if len(ids) != i+1 || ids[i] != id {
				t.Fatalf("unexpected admission requests %v", ids)
			}
		}
		cancel()
		if err := <-done; err != nil {
			t.Fatal(err)
		}
	})
}

func TestShutdown(t *testing.T) {
	for name, finish := range map[string]bool{"complete": true, "expire": false} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) { checkShutdown(t, finish) })
		})
	}
}

func checkShutdown(t *testing.T, finish bool) {
	l := listener{make(chan net.Conn), make(chan struct{})}
	ctx, stop := context.WithCancel(t.Context())
	defer stop()
	srv := &audiosocket.Server{Limit: 5, Grace: 2 * time.Second}
	done := make(chan error, 1)
	s := session.Session{
		Listen: func(ctx context.Context, r session.Read, report session.Report) error {
			if _, err := r(ctx); err != nil {
				return err
			}
			if err := report(session.Speech{ID: 1, Text: "да", Final: true}); err != nil {
				return err
			}
			<-ctx.Done()
			return ctx.Err()
		},
		Speak: func(ctx context.Context, _ string, send session.Send) error { return send(make([]byte, 320)) },
	}
	go func() {
		done <- srv.Serve(ctx, l, s, func(context.Context, [16]byte) (session.History, error) { return history{}, nil })
	}()
	var peers []net.Conn
	for range 5 {
		c, p := net.Pipe()
		defer p.Close()
		l.connections <- c
		if _, err := p.Write(append([]byte{1, 0, 16}, make([]byte, 16)...)); err != nil {
			t.Fatal(err)
		}
		if _, err := io.ReadFull(p, make([]byte, 323)); err != nil {
			t.Fatal(err)
		}
		peers = append(peers, p)
	}
	c, p := net.Pipe()
	defer p.Close()
	l.connections <- c
	var end [3]byte
	if _, err := io.ReadFull(p, end[:]); err != nil || end != [3]byte{} {
		t.Fatal("extra connection", err)
	}
	if !srv.Ready() {
		t.Fatal("not ready")
	}
	start := time.Now()
	stop()
	<-l.done
	synctest.Wait()
	if srv.Ready() {
		t.Fatal("still ready")
	}
	for _, p := range peers {
		if finish {
			if _, err := p.Write([]byte{16, 0, 2, 1, 1}); err != nil {
				t.Fatal(err)
			}
			if _, err := io.ReadFull(p, make([]byte, 323)); err != nil {
				t.Fatal(err)
			}
		}
		go io.Copy(io.Discard, p)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	stats := srv.Snapshot()
	if stats.Active != 0 || stats.Calls != 5 || stats.Rejected != 1 {
		t.Fatal(stats)
	}
	if finish {
		if time.Since(start) >= srv.Grace || stats.Errors != 0 || stats.Response.Count != 5 || stats.Interrupt.Count != 5 {
			t.Fatal(stats)
		}
	} else if time.Since(start) != srv.Grace || stats.Errors != 5 {
		t.Fatal(time.Since(start), stats)
	}
}
