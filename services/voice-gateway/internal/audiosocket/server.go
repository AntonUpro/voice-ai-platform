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
type Admit func(context.Context, [16]byte) (*session.Admission, error)

// Server serves one listener. Zero values allow one call and 10 seconds to drain.
type Server struct {
	Limit int
	Grace time.Duration
	metrics
}

func Serve(ctx context.Context, listener net.Listener, s session.Session, admit Admit) error {
	return new(Server).Serve(ctx, listener, s, admit)
}

func (srv *Server) Serve(ctx context.Context, listener net.Listener, s session.Session, admit Admit) error {
	if admit == nil {
		listener.Close()
		return errors.New("AudioSocket admission required")
	}
	return srv.serve(ctx, listener, s, admit)
}

// ServeLocalDialer trusts the isolated loopback shared with the development PBX.
// The dialplan uses a constant UUID and has no platform integration.
func ServeLocalDialer(ctx context.Context, listener net.Listener, s session.Session) error {
	return new(Server).ServeLocalDialer(ctx, listener, s)
}

func (srv *Server) ServeLocalDialer(ctx context.Context, listener net.Listener, s session.Session) error {
	addr, ok := listener.Addr().(*net.TCPAddr)
	if !ok || !addr.IP.IsLoopback() {
		listener.Close()
		return errors.New("local dialer requires a loopback listener")
	}
	return srv.serve(ctx, listener, s, nil)
}

func handshake(ctx context.Context, c net.Conn, admit Admit) (*Media, *session.Admission, error) {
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
	var admission *session.Admission
	if admit != nil {
		admission, err = admit(ctx, media.uuid)
		if err != nil {
			return nil, nil, err
		}
		if admission == nil || admission.History == nil {
			return nil, nil, errors.New("missing platform session")
		}
		if admission.Scenario == nil {
			err := errors.New("missing admitted scenario")
			return nil, nil, errors.Join(err, admission.Finish(session.Result{}, err))
		}
	}
	if err := ctx.Err(); err != nil {
		if admission != nil {
			admission.Finish(session.Result{}, err)
		}
		return nil, nil, err
	}
	return media, admission, nil
}

func (srv *Server) serve(ctx context.Context, listener net.Listener, s session.Session, admit Admit) error {
	defer listener.Close()
	grace := srv.Grace
	if grace <= 0 {
		grace = 10 * time.Second
	}
	active, cancel := context.WithCancel(context.WithoutCancel(ctx))
	defer cancel()
	srv.ready.Store(true)
	stopped := make(chan struct{})
	stop := context.AfterFunc(ctx, func() {
		srv.ready.Store(false)
		listener.Close()
		close(stopped)
	})
	defer srv.ready.Store(false)
	var acceptErr error
	slot := make(chan struct{}, max(1, srv.Limit))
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
				media, admission, err := handshake(ctx, c, admit)
				if err != nil {
					srv.reject()
					slog.Warn("AudioSocket handshake rejected")
					return
				}
				call, cancel := context.WithTimeout(active, 90*time.Second)
				defer cancel()
				slog.Info("call started")
				conversation := s
				if admission != nil {
					conversation.Scenario = admission.Scenario
					conversation.OnTurn = admission.Append
				}
				srv.begin()
				result, err := srv.run(call, conversation, media)
				if admission != nil {
					// Finish reports its own structured reconciliation error.
					err = errors.Join(err, admission.Finish(result, err))
				}
				srv.end(err, result.ModelFailed)
				slog.Info("call ended", "intent", result.Intent, "model_failed", result.ModelFailed, "failed", err != nil)
			})
		default:
			srv.reject()
			(&Media{Conn: c}).Close()
		}
	}
	srv.ready.Store(false)
	if !stop() {
		<-stopped
	}
	timer := time.AfterFunc(grace, cancel)
	defer timer.Stop()
	calls.Wait()
	return acceptErr
}
