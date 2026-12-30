package platform

import (
	"bytes"
	"context"
	"log/slog"
	"net"
	"strings"
	"sync"
	"testing"
	"time"

	pb "github.com/AntonUpro/voice-ai-platform/proto/gen/go/platform/v1"
	"github.com/AntonUpro/voice-ai-platform/services/voice-gateway/internal/session"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
)

const shopID = "11111111-1111-4111-8111-111111111111"

type endpoint struct {
	pb.UnimplementedVoiceServiceServer
	mu       sync.Mutex
	requests []proto.Message
	hang     bool
}

func (e *endpoint) record(ctx context.Context, r proto.Message) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	auth := metadata.ValueFromIncomingContext(ctx, "authorization")
	if len(auth) != 1 || auth[0] != "Bearer private-token" {
		return status.Error(codes.Unauthenticated, "missing token")
	}
	e.requests = append(e.requests, r)
	if len(e.requests)%2 == 1 {
		return status.Error(codes.Unavailable, "response lost")
	}
	return nil
}
func (e *endpoint) Open(ctx context.Context, r *pb.OpenRequest) (*pb.OpenResponse, error) {
	return &pb.OpenResponse{CallId: "call-1", SessionId: "session-1", ScenarioVersion: "order-v1"}, e.record(ctx, r)
}
func (e *endpoint) Append(ctx context.Context, r *pb.AppendRequest) (*pb.AppendResponse, error) {
	return &pb.AppendResponse{}, e.record(ctx, r)
}
func (e *endpoint) Finish(ctx context.Context, r *pb.FinishRequest) (*pb.FinishResponse, error) {
	err := e.record(ctx, r)
	if e.hang {
		<-ctx.Done()
		return nil, ctx.Err()
	}
	return &pb.FinishResponse{}, err
}

func TestDelivery(t *testing.T) {
	for _, hang := range []bool{false, true} {
		t.Run(map[bool]string{false: "lost-response", true: "unavailable"}[hang], func(t *testing.T) {
			l, err := net.Listen("tcp4", "127.0.0.1:0")
			if err != nil {
				t.Fatal(err)
			}
			srv := grpc.NewServer()
			e := &endpoint{hang: hang}
			pb.RegisterVoiceServiceServer(srv, e)
			go srv.Serve(l)
			defer srv.Stop()
			conn, err := grpc.NewClient(l.Addr().String(), grpc.WithTransportCredentials(insecure.NewCredentials()))
			if err != nil {
				t.Fatal(err)
			}
			defer conn.Close()
			var log bytes.Buffer
			c := New(conn, shopID, "private-token", slog.New(slog.NewJSONHandler(&log, nil)))
			ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
			defer cancel()
			h, err := c.Open(ctx, [16]byte{1})
			if err != nil {
				t.Fatal(err)
			}
			cancel()
			if h.Scenario == nil || h.Scenario.Start().Text != "Подтверждаете заказ?" {
				t.Fatal("expected legacy order-v1")
			}
			for _, turn := range []session.Turn{{Agent: true, Text: "secret question"}, {Text: "secret answer"}} {
				if err := h.Append(turn); err != nil {
					t.Fatal(err)
				}
			}
			start := time.Now()
			err = h.Finish(session.Result{Intent: "yes", Node: "accepted", Outcome: "finish"}, context.Canceled)
			if hang {
				if err == nil || time.Since(start) > 3*time.Second {
					t.Fatal("unbounded finish", err)
				}
				for _, value := range []string{"call-1", "session-1", shopID, "voice_finish_failed"} {
					if !strings.Contains(log.String(), value) {
						t.Fatal(log.String())
					}
				}
				if strings.Contains(log.String(), "secret") || strings.Contains(log.String(), "private-token") {
					t.Fatal("sensitive log")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			e.mu.Lock()
			defer e.mu.Unlock()
			if len(e.requests) != 8 {
				t.Fatal(len(e.requests))
			}
			for i := 0; i < 8; i += 2 {
				if !proto.Equal(e.requests[i], e.requests[i+1]) {
					t.Fatal("retry changed request")
				}
			}
			open := e.requests[0].(*pb.OpenRequest)
			if open.OwnerId == "" || open.OrganizationId != shopID {
				t.Fatal("missing ownership")
			}
			for i := 1; i <= 2; i++ {
				a := e.requests[2*i].(*pb.AppendRequest)
				if a.Sequence != uint32(i) || a.Key.SessionId != "session-1" || a.Key.OwnerId != open.OwnerId {
					t.Fatal("wrong turn")
				}
			}
			if f := e.requests[6].(*pb.FinishRequest); f.Reason != "canceled" || f.TerminalNode != "accepted" || f.DialogueOutcome != "finish" {
				t.Fatal("wrong retried outcome")
			}
		})
	}
}

type configRPC struct {
	pb.VoiceServiceClient
	response *pb.OpenResponse
	finished *pb.FinishRequest
}

func (c *configRPC) Open(context.Context, *pb.OpenRequest, ...grpc.CallOption) (*pb.OpenResponse, error) {
	return c.response, nil
}
func (c *configRPC) Finish(_ context.Context, r *pb.FinishRequest, _ ...grpc.CallOption) (*pb.FinishResponse, error) {
	c.finished = r
	return &pb.FinishResponse{}, nil
}

func TestAdmissionConfiguration(t *testing.T) {
	const graph = `{"start_node":"bye","nodes":{"bye":{"type":"finish","text":"Спасибо, {{name}}!"}}}`
	for _, tc := range []struct {
		name, version, graph string
		valid                bool
	}{
		{"delivery", "delivery-v1", graph, true},
		{"missing graph", "other", "", false},
		{"missing version", "", graph, false},
		{"bad graph", "other", "{", false},
		{"no fallback on corruption", "order-v1", "{", false},
		{"missing variable", "delivery-v1", strings.Replace(graph, "name", "missing", 1), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rpc := &configRPC{response: &pb.OpenResponse{CallId: "c", SessionId: "s", ScenarioVersion: tc.version, ScenarioJson: []byte(tc.graph), Variables: map[string]string{"name": "Ира"}}}
			client := Client{rpc: rpc, org: shopID, log: slog.Default()}
			admission, err := client.Open(t.Context(), [16]byte{1})
			if tc.valid {
				if err != nil {
					t.Fatal(err)
				}
				defer admission.Finish(session.Result{}, nil)
				if admission.Scenario.Start().Text != "Спасибо, Ира!" || rpc.finished != nil {
					t.Fatal("wrong bound scenario")
				}
			} else if err == nil || admission != nil || rpc.finished.GetReason() != "failed" || rpc.finished.GetKey().GetSessionId() != "s" {
				t.Fatal("bad admission did not close the opened session", err)
			}
		})
	}
}

func TestFinishDialogue(t *testing.T) {
	for _, tc := range []struct {
		name             string
		result           session.Result
		cause            error
		reason, terminal string
	}{
		{"before decision", session.Result{Node: "order"}, session.ErrDisconnected, "disconnected", ""},
		{"last reply", session.Result{Node: "accepted", Intent: "no", Outcome: "finish"}, session.ErrDisconnected, "disconnected", "accepted"},
		{"step limit", session.Result{Intent: "unknown", Outcome: "max_steps"}, nil, "completed", ""},
		{"clarification limit", session.Result{Intent: "unknown", Outcome: "max_clarifications"}, nil, "completed", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rpc := &configRPC{response: &pb.OpenResponse{CallId: "c", SessionId: "s", ScenarioVersion: "order-v1"}}
			client := Client{rpc: rpc, org: shopID, log: slog.Default()}
			admission, err := client.Open(t.Context(), [16]byte{1})
			if err != nil {
				t.Fatal(err)
			}
			if err := admission.Finish(tc.result, tc.cause); err != nil {
				t.Fatal(err)
			}
			f := rpc.finished
			if f == nil || f.Reason != tc.reason || f.TerminalNode != tc.terminal || f.DialogueOutcome != string(tc.result.Outcome) || f.Intent != string(tc.result.Intent) {
				t.Fatalf("unexpected Finish: %v", f)
			}
		})
	}
}
