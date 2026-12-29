package audiosocket

import (
	"context"
	"log/slog"
	"net"
	"sync"
	"time"

	"github.com/AntonUpro/voice-ai-platform/services/voice-gateway/internal/session"
)

// Serve owns a private listener shared only with the local PBX.
// The CPU model stack is configured for one simultaneous conversation.
func Serve(ctx context.Context, listener net.Listener, s session.Session) error {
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
				c.SetReadDeadline(time.Now().Add(3 * time.Second))
				media, err := Open(c)
				if err != nil {
					slog.Warn("handshake", "error", err)
					return
				}
				c.SetReadDeadline(time.Time{})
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
