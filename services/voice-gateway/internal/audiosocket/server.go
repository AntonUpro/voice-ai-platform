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
type Admit func(context.Context, [16]byte) (session.History, error)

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

func handshake(ctx context.Context, c net.Conn, admit Admit) (*Media, session.History, error) {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	deadline, _ := ctx.Deadline()
	if err := c.SetReadDeadline(deadline); err != nil {
		return nil, nil, err
	}
	media, err := Open(c)
	if err != nil {
		return nil, nil, err
	}
	if err := c.SetReadDeadline(time.Time{}); err != nil {
		return nil, nil, err
	}
	var history session.History
	if admit != nil {
		history, err = admit(ctx, media.uuid)
		if err != nil {
			return nil, nil, err
		}
		if history == nil {
			return nil, nil, errors.New("missing platform session")
		}
	}
	if err := ctx.Err(); err != nil {
		if history != nil {
			history.Finish(session.Result{}, err)
		}
		return nil, nil, err
	}
	return media, history, nil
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
				media, history, err := handshake(ctx, c, admit)
				if err != nil {
					slog.Warn("AudioSocket handshake rejected")
					return
				}
				call, cancel := context.WithTimeout(ctx, 90*time.Second)
				defer cancel()
				slog.Info("call started")
				conversation := s
				if history != nil {
					conversation.OnTurn = history.Append
				}
				result, err := conversation.Run(call, media)
				if history != nil {
					// Finish reports its own structured reconciliation error.
					err = errors.Join(err, history.Finish(result, err))
				}
				slog.Info("call ended", "intent", result.Intent, "model_failed", result.ModelFailed, "failed", err != nil)
			})
		default:
			(&Media{Conn: c}).Close()
		}
	}
	calls.Wait()
	return acceptErr
}
