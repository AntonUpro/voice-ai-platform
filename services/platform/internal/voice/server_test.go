package voice

import (
	"context"
	"net"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/AntonUpro/voice-ai-platform/internal/dialogue"
	pb "github.com/AntonUpro/voice-ai-platform/proto/gen/go/platform/v1"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
)

const shopID = "11111111-1111-4111-8111-111111111111"
const otherID = "22222222-2222-4222-8222-222222222222"

type memory struct {
	mu    sync.Mutex
	call  record
	turns []turn
}

func (m *memory) update(ctx context.Context, k lookup, change func(*record) error) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if k.org != shopID || k.session != "" && m.call.session != k.session || k.session == "" && k.admission != [16]byte{1} {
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
	ctx, c := testVoiceClient(t, db)
	id := [16]byte{1}
	req := &pb.OpenRequest{OrganizationId: shopID, Admission: id[:], OwnerId: "owner"}
	check := func(err error, code codes.Code) {
		t.Helper()
		if status.Code(err) != code {
			t.Fatalf("expected %v, got %v", code, err)
		}
	}
	_, err := c.Open(ctx, req)
	check(err, codes.Unauthenticated)
	ctx = metadata.AppendToOutgoingContext(ctx, "authorization", "Bearer test")
	req.OrganizationId = otherID
	_, err = c.Open(ctx, req)
	check(err, codes.PermissionDenied)
	req.OrganizationId = shopID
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
			r, e := c.Open(ctx, &pb.OpenRequest{OrganizationId: shopID, Admission: id[:], OwnerId: owner})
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
	key := &pb.SessionKey{OrganizationId: shopID, SessionId: r.SessionId, OwnerId: loser.owner}
	a := &pb.AppendRequest{Key: key, Sequence: 1, Speaker: pb.Speaker_SPEAKER_AGENT, Text: "вопрос"}
	f := &pb.FinishRequest{Key: key, Intent: "yes", Reason: "completed"}
	_, err = c.Append(ctx, a)
	check(err, codes.PermissionDenied)
	_, err = c.Finish(ctx, f)
	check(err, codes.PermissionDenied)
	key.OwnerId = winner.owner
	key.OrganizationId = otherID
	_, err = c.Append(ctx, a)
	check(err, codes.PermissionDenied)
	_, err = c.Finish(ctx, f)
	check(err, codes.PermissionDenied)
	key.OrganizationId = shopID
	a.Sequence = 2
	_, err = c.Append(ctx, a)
	check(err, codes.FailedPrecondition)
	a.Sequence = 1
	question := strings.Repeat("я", 4096)
	for _, text := range []string{question + "!", "a\x00b"} {
		a.Text = text
		_, err = c.Append(ctx, a)
		check(err, codes.InvalidArgument)
	}
	a.Text = question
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
	a.Sequence, a.Text, a.Speaker = 1, question, pb.Speaker_SPEAKER_AGENT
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
	s := server{db: m, org: shopID, token: "test"}
	ctx := metadata.NewIncomingContext(t.Context(), metadata.Pairs("authorization", "Bearer test"))
	id := [16]byte{1}
	req := &pb.OpenRequest{OrganizationId: shopID, OwnerId: "owner", Admission: id[:]}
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

func TestOpenConfiguration(t *testing.T) {
	m := &memory{call: record{
		callID: "call", version: "delivery-v1", expires: time.Now().Add(time.Hour),
		graph:     []byte(`{"start_node":"ask","nodes":{"ask":{"type":"finish","text":"{{name}}, заказ {{order_id}}"}}}`),
		variables: map[string]string{"name": "Ира", "order_id": "1452"},
	}}
	exerciseConfig(t, m, [16]byte{1})
}

func exerciseConfig(t *testing.T, db store, id [16]byte) {
	t.Helper()
	ctx, c := testVoiceClient(t, db)
	ctx = metadata.AppendToOutgoingContext(ctx, "authorization", "Bearer test")
	req := &pb.OpenRequest{OrganizationId: shopID, Admission: id[:], OwnerId: "owner"}
	first, err := c.Open(ctx, req)
	if err != nil || first.ScenarioVersion != "delivery-v1" || first.Variables["name"] != "Ира" {
		t.Fatal("missing configuration", err)
	}
	scenario, err := dialogue.Load(first.ScenarioJson, first.Variables)
	if err != nil {
		t.Fatal(err)
	}
	if text := scenario.Start().Text; !strings.Contains(text, "Ира") || !strings.Contains(text, "1452") {
		t.Fatal("missing call variables")
	}
	again, err := c.Open(ctx, req)
	if err != nil || !proto.Equal(first, again) {
		t.Fatal("changed admission", err)
	}
	req.OwnerId = "another"
	if r, err := c.Open(ctx, req); r != nil || status.Code(err) != codes.AlreadyExists {
		t.Fatal("different owner got admission", err)
	}
	req.OrganizationId = otherID
	req.OwnerId = "owner"
	if r, err := c.Open(ctx, req); r != nil || status.Code(err) != codes.PermissionDenied {
		t.Fatal("foreign organization got admission", err)
	}
}

func testVoiceClient(t *testing.T, db store) (context.Context, pb.VoiceServiceClient) {
	t.Helper()
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	srv := grpc.NewServer()
	pb.RegisterVoiceServiceServer(srv, &server{db: db, org: shopID, token: "test"})
	go srv.Serve(l)
	t.Cleanup(srv.Stop)
	conn, err := grpc.NewClient(l.Addr().String(), grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	c := pb.NewVoiceServiceClient(conn)
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	t.Cleanup(cancel)
	return ctx, c
}

const finishGraph = `{
 "start_node":"order","nodes":{
  "order":{"type":"question","text":"Заказ?","transitions":{"yes":"date","no":"declined","unknown":"order"}},
  "date":{"type":"question","text":"Завтра?","transitions":{"yes":"agreed","no":"reschedule","unknown":"order"}},
  "declined":{"type":"finish","text":"Отказ"},
  "reschedule":{"type":"finish","text":"Перенос"},
  "agreed":{"type":"finish","text":"Спасибо"}
 }}`

func TestFinishOutcome(t *testing.T) {
	m := &memory{call: record{callID: "call", version: "shop-v1", expires: time.Now().Add(time.Hour), graph: []byte(finishGraph)}}
	ctx, c := testVoiceClient(t, m)
	ctx = metadata.AppendToOutgoingContext(ctx, "authorization", "Bearer test")
	id := [16]byte{1}
	opened, err := c.Open(ctx, &pb.OpenRequest{OrganizationId: shopID, OwnerId: "owner", Admission: id[:]})
	if err != nil {
		t.Fatal(err)
	}
	key := &pb.SessionKey{OrganizationId: shopID, OwnerId: "owner", SessionId: opened.SessionId}
	for _, tc := range []struct{ outcome, node, intent string }{
		{"", "declined", "no"}, {"invalid", "", "unknown"}, {"finish", "", "no"}, {"finish", "order", "no"},
		{"finish", "accepted", "no"}, {"finish", "declined", ""}, {"max_steps", "declined", "unknown"}, {"max_clarifications", "", "yes"},
	} {
		_, err := c.Finish(ctx, &pb.FinishRequest{Key: key, Reason: "completed", Intent: tc.intent, DialogueOutcome: tc.outcome, TerminalNode: tc.node})
		if status.Code(err) != codes.InvalidArgument {
			t.Fatalf("invalid result %+v: %v", tc, err)
		}
	}
	f := &pb.FinishRequest{Key: key, Reason: "completed", Intent: "no", DialogueOutcome: "finish", TerminalNode: "declined"}
	for range 2 {
		if _, err := c.Finish(ctx, f); err != nil {
			t.Fatal(err)
		}
	}
	key.OwnerId = "other"
	if _, err := c.Finish(ctx, f); status.Code(err) != codes.PermissionDenied {
		t.Fatal("wrong owner", err)
	}
	key.OwnerId = "owner"
	key.OrganizationId = otherID
	if _, err := c.Finish(ctx, f); status.Code(err) != codes.PermissionDenied {
		t.Fatal("wrong organization", err)
	}
	key.OrganizationId = shopID
	f.TerminalNode = "reschedule"
	if _, err := c.Finish(ctx, f); status.Code(err) != codes.AlreadyExists {
		t.Fatal("conflicting terminal", err)
	}
	f.TerminalNode = "declined"
	if _, err := c.Finish(ctx, f); err != nil {
		t.Fatal("first outcome was overwritten", err)
	}
}

func TestRejectLegacyOrganization(t *testing.T) {
	s := New(nil, "shop", "test")
	ctx := metadata.NewIncomingContext(t.Context(), metadata.Pairs("authorization", "Bearer test"))
	_, err := s.Open(ctx, &pb.OpenRequest{OrganizationId: "shop"})
	if status.Code(err) != codes.PermissionDenied {
		t.Fatal(err)
	}
}
