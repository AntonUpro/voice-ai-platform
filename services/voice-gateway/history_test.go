package main

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"net"
	"sync"
	"testing"
	"time"

	pb "github.com/AntonUpro/voice-ai-platform/proto/gen/go/platform/v1"
	"github.com/AntonUpro/voice-ai-platform/services/voice-gateway/internal/audiosocket"
	"github.com/AntonUpro/voice-ai-platform/services/voice-gateway/internal/platform"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
)

const shopID = "11111111-1111-4111-8111-111111111111"

// Keep every request, including duplicates, so a second Finish cannot be hidden
// by the idempotency of the production service.
type voiceRecorder struct {
	pb.UnimplementedVoiceServiceServer
	mu       sync.Mutex
	id       [16]byte
	config   *pb.OpenResponse
	requests []proto.Message
}

func (v *voiceRecorder) Open(_ context.Context, r *pb.OpenRequest) (*pb.OpenResponse, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	if !bytes.Equal(r.Admission, v.id[:]) {
		return nil, status.Error(codes.PermissionDenied, "unknown admission")
	}
	v.requests = append(v.requests, r)
	return v.config, nil
}

func (v *voiceRecorder) Append(_ context.Context, r *pb.AppendRequest) (*pb.AppendResponse, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.requests = append(v.requests, r)
	return &pb.AppendResponse{}, nil
}

func (v *voiceRecorder) Finish(_ context.Context, r *pb.FinishRequest) (*pb.FinishResponse, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.requests = append(v.requests, r)
	return &pb.FinishResponse{}, nil
}

func localListener(t *testing.T) net.Listener {
	t.Helper()
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	return l
}

func TestAudioSocketHistory(t *testing.T) {
	example := deliveryExample(t)
	for _, tc := range []struct {
		name                 string
		id                   [16]byte
		config               *pb.OpenResponse
		turns                []string
		intent, node, reason string
	}{
		{"legacy", [16]byte{1}, &pb.OpenResponse{CallId: "a", SessionId: "one", ScenarioVersion: "order-v1"},
			[]string{"Подтверждаете заказ?", "да", "Ответ принят"}, "yes", "accepted", "completed"},
		{"delivery", [16]byte{2}, &pb.OpenResponse{CallId: "b", SessionId: "two", ScenarioVersion: "delivery-v1", ScenarioJson: example.Scenario, Variables: example.Variables},
			[]string{orderQuestion, "да", deliveryQuestion, "нет", rescheduleReply}, "no", "reschedule", "completed"},
		{"disconnect", [16]byte{3}, &pb.OpenResponse{CallId: "c", SessionId: "three", ScenarioVersion: "delivery-v1", ScenarioJson: example.Scenario, Variables: example.Variables},
			[]string{orderQuestion}, "", "", "disconnected"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rpc := localListener(t)
			recorder := &voiceRecorder{id: tc.id, config: tc.config}
			server := grpc.NewServer()
			pb.RegisterVoiceServiceServer(server, recorder)
			go server.Serve(rpc)
			defer server.Stop()
			conn, err := grpc.NewClient(rpc.Addr().String(), grpc.WithTransportCredentials(insecure.NewCredentials()))
			if err != nil {
				t.Fatal(err)
			}
			defer conn.Close()
			client := platform.New(conn, shopID, "test-token", slog.Default())

			audio := localListener(t)
			ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
			gateway := new(audiosocket.Server)
			done := make(chan error, 1)
			go func() { done <- gateway.Serve(ctx, audio, frameSession(), client.Open) }()
			defer cancel()
			playCall(t, audio.Addr().String(), tc.id, tc.turns, tc.reason == "disconnected")
			cancel()
			if err := <-done; err != nil {
				t.Fatal(err)
			}
			// Serve joins history delivery even though the peer already saw hangup.
			recorder.mu.Lock()
			defer recorder.mu.Unlock()
			got := recorder.requests
			if len(got) != len(tc.turns)+2 {
				t.Fatalf("unexpected RPCs: %v", got)
			}
			open, ok := got[0].(*pb.OpenRequest)
			if !ok || open.OrganizationId != shopID || open.OwnerId == "" || !bytes.Equal(open.Admission, tc.id[:]) {
				t.Fatal(got[0])
			}
			key := &pb.SessionKey{OrganizationId: shopID, OwnerId: open.OwnerId, SessionId: tc.config.SessionId}
			for i, text := range tc.turns {
				speaker := pb.Speaker_SPEAKER_AGENT
				if i%2 == 1 {
					speaker = pb.Speaker_SPEAKER_CALLER
				}
				want := &pb.AppendRequest{Key: key, Sequence: uint32(i + 1), Speaker: speaker, Text: text}
				if !proto.Equal(got[i+1], want) {
					t.Fatalf("got %v, want %v", got[i+1], want)
				}
			}
			finish := &pb.FinishRequest{Key: key, Reason: tc.reason, Intent: tc.intent, TerminalNode: tc.node}
			if tc.node != "" {
				finish.DialogueOutcome = "finish"
			}
			if last := got[len(got)-1]; !proto.Equal(last, finish) {
				t.Fatalf("got %v, want %v", last, finish)
			}
		})
	}
}

func playCall(t *testing.T, addr string, id [16]byte, turns []string, disconnect bool) {
	t.Helper()
	c, err := net.DialTimeout("tcp4", addr, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	if err := c.SetDeadline(time.Now().Add(4 * time.Second)); err != nil {
		t.Fatal(err)
	}
	write := func(b []byte) {
		t.Helper()
		if _, err := c.Write(b); err != nil {
			t.Fatal(err)
		}
	}
	check := func(want []byte) {
		t.Helper()
		got := make([]byte, len(want))
		if _, err := io.ReadFull(c, got); err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(got, want) {
			t.Fatalf("got %q, want %q", bytes.TrimRight(got, "\x00"), bytes.TrimRight(want, "\x00"))
		}
	}
	write(append([]byte{1, 0, 16}, id[:]...))
	for i, text := range turns {
		frame := make([]byte, 323)
		copy(frame, []byte{16, 1, 64})
		copy(frame[3:], text)
		if i%2 == 0 {
			check(frame)
		} else {
			write(frame)
		}
	}
	if disconnect {
		write([]byte{0, 0, 0})
	}
	check([]byte{0, 0, 0})
}
