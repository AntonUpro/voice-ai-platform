package audiosocket

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"sync"
	"time"

	"github.com/AntonUpro/voice-ai-platform/services/voice-gateway/internal/session"
)

// Admit checks the AudioSocket UUID against an outstanding call.
// Implementations must honor cancellation and deadlines.
type Admit func(context.Context, [16]byte) error

func Serve(ctx context.Context, listener net.Listener, s session.Session, admit Admit) error {
	if admit == nil {
		listener.Close()
		return errors.New("AudioSocket admission required")
	}
	return serve(ctx, listener, s, admit)
}

// ServeLocalDialer trusts the isolated loopback shared with the development PBX.
// The dialplan uses a constant UUID and has no platform integration.
func ServeLocalDialer(ctx context.Context, listener net.Listener, s session.Session) error {
	addr, ok := listener.Addr().(*net.TCPAddr)
	if !ok || !addr.IP.IsLoopback() {
		listener.Close()
		return errors.New("local dialer requires a loopback listener")
	}
	return serve(ctx, listener, s, nil)
}

func handshake(ctx context.Context, c net.Conn, admit Admit) (*Media, error) {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	deadline, _ := ctx.Deadline()
	if err := c.SetReadDeadline(deadline); err != nil {
		return nil, err
	}
	media, err := Open(c)
	if err != nil {
		return nil, err
	}
	if admit != nil {
		if err := admit(ctx, media.uuid); err != nil {
			return nil, err
		}
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return media, c.SetReadDeadline(time.Time{})
}

// The CPU model stack is configured for one simultaneous conversation.
func serve(ctx context.Context, listener net.Listener, s session.Session, admit Admit) error {
	defer listener.Close()
	stop := context.AfterFunc(ctx, func() { listener.Close() })
	defer stop()
	var acceptErr error
	slot := make(chan struct{}, 1)
	var calls sync.WaitGroup
	slog.Info("AudioSocket ready")
	for {
		c, err := listener.Accept()
		if err != nil {
			if ctx.Err() == nil {
				acceptErr = err
			}
			break
		}
		select {
		case slot <- struct{}{}:
			calls.Go(func() {
				defer func() { <-slot }()
				defer c.Close()
				media, err := handshake(ctx, c, admit)
				if err != nil {
					slog.Warn("AudioSocket handshake rejected")
					return
				}
				call, cancel := context.WithTimeout(ctx, 90*time.Second)
				defer cancel()
				slog.Info("call started")
				result, err := s.Run(call, media)
				slog.Info("call ended", "intent", result.Intent, "model_failed", result.ModelFailed, "error", err)
			})
		default:
			(&Media{Conn: c}).Close()
		}
	}
	calls.Wait()
	return acceptErr
}
