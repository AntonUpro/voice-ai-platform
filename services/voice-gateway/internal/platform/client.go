// Package platform records admitted AudioSocket calls through internal gRPC.
package platform

import (
	"context"
	"crypto/rand"
	"errors"
	"log/slog"
	"time"

	"github.com/AntonUpro/voice-ai-platform/internal/dialogue"
	pb "github.com/AntonUpro/voice-ai-platform/proto/gen/go/platform/v1"
	"github.com/AntonUpro/voice-ai-platform/services/voice-gateway/internal/session"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

type Client struct {
	rpc        pb.VoiceServiceClient
	org, token string
	log        *slog.Logger
}

func New(conn grpc.ClientConnInterface, org, token string, log *slog.Logger) *Client {
	return &Client{pb.NewVoiceServiceClient(conn), org, token, log}
}

// Each retry uses the same request, including the original idempotency key.
func (c *Client) deliver(ctx context.Context, call func(context.Context) error) error {
	ctx = metadata.AppendToOutgoingContext(ctx, "authorization", "Bearer "+c.token)
	var err error
	for range 2 {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		attempt, cancel := context.WithTimeout(ctx, 750*time.Millisecond)
		err = call(attempt)
		cancel()
		switch status.Code(err) {
		case codes.Unavailable, codes.DeadlineExceeded:
		default:
			return err
		}
	}
	return err
}

func (c *Client) Open(ctx context.Context, id [16]byte) (*session.Admission, error) {
	req := &pb.OpenRequest{OrganizationId: c.org, Admission: id[:], OwnerId: rand.Text()}
	var opened *pb.OpenResponse
	err := c.deliver(ctx, func(ctx context.Context) error {
		var err error
		opened, err = c.rpc.Open(ctx, req)
		return err
	})
	if err != nil {
		return nil, err
	}
	if opened.GetSessionId() == "" {
		return nil, errors.New("invalid session identity")
	}
	h := &history{
		client: c,
		log:    c.log.With("organization_id", c.org, "call_id", opened.CallId, "session_id", opened.SessionId),
		key:    &pb.SessionKey{OrganizationId: c.org, SessionId: opened.SessionId, OwnerId: req.OwnerId},
		turns:  make(chan session.Turn, 16),
		done:   make(chan struct{}),
	}
	// The admission deadline ends before the first turn.
	worker, stop := context.WithCancel(context.WithoutCancel(ctx))
	h.stop = stop
	go func() {
		defer close(h.done)
		h.writeErr = h.write(worker)
	}()
	scenario, err := bindScenario(opened)
	if err != nil {
		return nil, errors.Join(err, h.Finish(session.Result{}, err))
	}
	return &session.Admission{History: h, Scenario: scenario}, nil
}

func bindScenario(opened *pb.OpenResponse) (*dialogue.Scenario, error) {
	if opened.CallId == "" || opened.ScenarioVersion == "" {
		return nil, errors.New("incomplete voice admission")
	}
	if len(opened.ScenarioJson) == 0 {
		if opened.ScenarioVersion == "order-v1" {
			return dialogue.Order(), nil
		}
		return nil, errors.New("missing scenario graph")
	}
	return dialogue.Load(opened.ScenarioJson, opened.Variables)
}

type history struct {
	client   *Client
	log      *slog.Logger
	key      *pb.SessionKey
	turns    chan session.Turn
	done     chan struct{}
	writeErr error
	stop     context.CancelFunc
}

// Only the session loop appends. A slow database must not delay interruption.
func (h *history) Append(t session.Turn) error {
	select {
	case <-h.done:
		return h.writeErr
	default:
	}
	select {
	case h.turns <- t:
		return nil
	default:
		h.log.Error("voice_transcript_overflow")
		return errors.New("voice transcript queue full")
	}
}

func (h *history) write(ctx context.Context) error {
	var seq uint32
	for t := range h.turns {
		seq++
		speaker := pb.Speaker_SPEAKER_CALLER
		if t.Agent {
			speaker = pb.Speaker_SPEAKER_AGENT
		}
		req := &pb.AppendRequest{Key: h.key, Sequence: seq, Speaker: speaker, Text: t.Text}
		err := h.client.deliver(ctx, func(ctx context.Context) error {
			_, err := h.client.rpc.Append(ctx, req)
			return err
		})
		if err != nil {
			h.log.Error("voice_append_failed", "sequence", seq, "code", status.Code(err).String())
			return err
		}
	}
	return nil
}

func reason(err error) string {
	switch {
	case err == nil:
		return "completed"
	case errors.Is(err, session.ErrDisconnected):
		return "disconnected"
	case errors.Is(err, session.ErrSilence):
		return "silence"
	case errors.Is(err, context.Canceled):
		return "canceled"
	default:
		return "failed"
	}
}

// Finish is called once after Run has released media. Bound transcript drain
// independently so a stuck Append cannot consume the Finish budget.
func (h *history) Finish(result session.Result, cause error) error {
	close(h.turns)
	timer := time.AfterFunc(1500*time.Millisecond, h.stop)
	<-h.done
	timer.Stop()
	h.stop()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	req := &pb.FinishRequest{
		Key: h.key, Intent: string(result.Intent), Reason: reason(cause),
		ModelFailed: result.ModelFailed, DialogueOutcome: string(result.Outcome),
	}
	// Before a decision Node identifies the pending question.
	if result.Outcome == dialogue.Finished {
		req.TerminalNode = result.Node
	}
	err := h.client.deliver(ctx, func(ctx context.Context) error {
		_, err := h.client.rpc.Finish(ctx, req)
		return err
	})
	if err != nil {
		h.log.Error("voice_finish_failed", "code", status.Code(err).String())
	}
	return errors.Join(h.writeErr, err)
}
