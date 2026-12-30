package voice

import (
	"context"
	"net"
	"sync"
	"testing"
	"time"

	pb "github.com/AntonUpro/voice-ai-platform/proto/gen/go/platform/v1"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

type memory struct {
	mu    sync.Mutex
	call  record
	turns []turn
}

func (m *memory) update(ctx context.Context, k lookup, change func(*record) error) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if k.org != "shop" || k.session != "" && m.call.session != k.session || k.session == "" && k.admission != [16]byte{1} {
		return denied
	}
	c := m.call
	c.sequence = min(k.sequence, uint32(len(m.turns)))
	if c.sequence > 0 {
		c.turn = m.turns[c.sequence-1]
	}
	if err := change(&c); err != nil {
		return err
	}
	if c.sequence > uint32(len(m.turns)) {
		m.turns = append(m.turns, c.turn)
	}
	m.call = c
	return nil
}

func exercise(t *testing.T, db store) {
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	srv := grpc.NewServer()
	pb.RegisterVoiceServiceServer(srv, &server{db: db, org: "shop", token: "test"})
	go srv.Serve(l)
	defer srv.Stop()
	conn, err := grpc.NewClient(l.Addr().String(), grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	c := pb.NewVoiceServiceClient(conn)
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	id := [16]byte{1}
	req := &pb.OpenRequest{OrganizationId: "shop", Admission: id[:], OwnerId: "owner"}
	check := func(err error, code codes.Code) {
		t.Helper()
		if status.Code(err) != code {
			t.Fatalf("expected %v, got %v", code, err)
		}
	}
	_, err = c.Open(ctx, req)
	check(err, codes.Unauthenticated)
	ctx = metadata.AppendToOutgoingContext(ctx, "authorization", "Bearer test")
	req.OrganizationId = "other"
	_, err = c.Open(ctx, req)
	check(err, codes.PermissionDenied)
	req.OrganizationId = "shop"
	id[0] = 2
	_, err = c.Open(ctx, req)
	check(err, codes.PermissionDenied)
	id[0] = 1
	type answer struct {
		owner  string
		opened *pb.OpenResponse
		err    error
	}
	results := make(chan answer, 2)
	for _, owner := range []string{"a", "b"} {
		go func() {
			r, e := c.Open(ctx, &pb.OpenRequest{OrganizationId: "shop", Admission: id[:], OwnerId: owner})
			results <- answer{owner, r, e}
		}()
	}
	winner, loser := <-results, <-results
	if winner.err != nil {
		winner, loser = loser, winner
	}
	check(winner.err, codes.OK)
	check(loser.err, codes.AlreadyExists)
	req.OwnerId = winner.owner
	r, err := c.Open(ctx, req)
	check(err, codes.OK)
	if r.CallId != "call" || r.SessionId == "" || r.SessionId != winner.opened.SessionId || r.ScenarioVersion != "order-v1" {
		t.Fatal(r)
	}
	key := &pb.SessionKey{OrganizationId: "shop", SessionId: r.SessionId, OwnerId: loser.owner}
	a := &pb.AppendRequest{Key: key, Sequence: 1, Speaker: pb.Speaker_SPEAKER_AGENT, Text: "вопрос"}
	f := &pb.FinishRequest{Key: key, Intent: "yes", Reason: "completed"}
	_, err = c.Append(ctx, a)
	check(err, codes.PermissionDenied)
	_, err = c.Finish(ctx, f)
	check(err, codes.PermissionDenied)
	key.OwnerId = winner.owner
	key.OrganizationId = "other"
	_, err = c.Append(ctx, a)
	check(err, codes.PermissionDenied)
	_, err = c.Finish(ctx, f)
	check(err, codes.PermissionDenied)
	key.OrganizationId = "shop"
	a.Sequence = 2
	_, err = c.Append(ctx, a)
	check(err, codes.FailedPrecondition)
	a.Sequence = 1
	for range 2 {
		_, err = c.Append(ctx, a)
		check(err, codes.OK)
	}
	a.Text = "да"
	_, err = c.Append(ctx, a)
	check(err, codes.AlreadyExists)
	a.Sequence = 2
	a.Speaker = pb.Speaker_SPEAKER_CALLER
	_, err = c.Append(ctx, a)
	check(err, codes.OK)
	a.Sequence, a.Text, a.Speaker = 1, "вопрос", pb.Speaker_SPEAKER_AGENT
	_, err = c.Append(ctx, a)
	check(err, codes.OK)
	for range 2 {
		_, err = c.Finish(ctx, f)
		check(err, codes.OK)
	}
	_, err = c.Append(ctx, a)
	check(err, codes.OK)
	f.Intent = "no"
	_, err = c.Finish(ctx, f)
	check(err, codes.AlreadyExists)
	a.Sequence = 3
	_, err = c.Append(ctx, a)
	check(err, codes.FailedPrecondition)
	_, err = c.Open(ctx, req)
	check(err, codes.FailedPrecondition)
}

func TestVoiceRPC(t *testing.T) {
	m := &memory{call: record{callID: "call", version: "order-v1", expires: time.Now().Add(time.Hour)}}
	exercise(t, m)
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(m.turns) != 2 || m.call.outcome.intent != "yes" {
		t.Fatal("missing or duplicate writes")
	}
}

func TestAdmissionLifetime(t *testing.T) {
	m := &memory{call: record{callID: "call", version: "order-v1", expires: time.Now().Add(-time.Minute)}}
	s := server{db: m, org: "shop", token: "test"}
	ctx := metadata.NewIncomingContext(t.Context(), metadata.Pairs("authorization", "Bearer test"))
	id := [16]byte{1}
	req := &pb.OpenRequest{OrganizationId: "shop", OwnerId: "owner", Admission: id[:]}
	if _, err := s.Open(ctx, req); status.Code(err) != codes.PermissionDenied {
		t.Fatal(err)
	}
	m.call.expires = time.Now().Add(time.Minute)
	m.call.revoked = true
	if _, err := s.Open(ctx, req); status.Code(err) != codes.PermissionDenied {
		t.Fatal(err)
	}
	m.call.revoked = false
	if _, err := s.Open(ctx, req); err != nil {
		t.Fatal(err)
	}
	m.call.version = "changed"
	r, err := s.Open(ctx, req)
	if err != nil || r.ScenarioVersion != "order-v1" {
		t.Fatal(r, err)
	}
}
