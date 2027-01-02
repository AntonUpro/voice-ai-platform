package grpc

import (
	"context"

	pb "github.com/AntonUpro/voice-ai-platform/proto/gen/go/platform/v1"
	app "github.com/AntonUpro/voice-ai-platform/services/platform/internal/identity/application"
	"google.golang.org/grpc"
	"google.golang.org/grpc/metadata"
	"google.golang.org/protobuf/types/known/timestamppb"
)

func incoming(ctx context.Context, key string) string {
	values := metadata.ValueFromIncomingContext(ctx, key)
	if len(values) != 1 {
		return ""
	}
	return values[0]
}

func (s *Server) Login(ctx context.Context, r *pb.LoginRequest) (*pb.LoginResponse, error) {
	token, err := s.Sessions.Login(ctx, r.Email, r.Password, incoming(ctx, "client-agent"))
	if err != nil {
		return nil, rpcError(err)
	}
	return &pb.LoginResponse{}, grpc.SetHeader(ctx, metadata.Pairs("session-token", token))
}

func (s *Server) GetProfile(ctx context.Context, _ *pb.GetProfileRequest) (*pb.GetProfileResponse, error) {
	var p app.Profile
	err := s.Sessions.WithSession(ctx, incoming(ctx, "session-token"), func(a app.SessionAccess) error {
		var err error
		p, err = a.Profile(ctx)
		return err
	})
	return &pb.GetProfileResponse{Name: p.Name, Email: p.Email}, rpcError(err)
}

func (s *Server) UpdateProfile(ctx context.Context, r *pb.UpdateProfileRequest) (*pb.UpdateProfileResponse, error) {
	return &pb.UpdateProfileResponse{}, rpcError(s.Sessions.Rename(ctx, incoming(ctx, "session-token"), r.Name))
}

func (s *Server) ListSessions(ctx context.Context, _ *pb.ListSessionsRequest) (*pb.ListSessionsResponse, error) {
	var sessions []app.Session
	err := s.Sessions.WithSession(ctx, incoming(ctx, "session-token"), func(a app.SessionAccess) error {
		var err error
		sessions, err = a.List(ctx)
		return err
	})
	if err != nil {
		return nil, rpcError(err)
	}
	out := &pb.ListSessionsResponse{}
	for _, v := range sessions {
		out.Sessions = append(out.Sessions, &pb.UserSession{Id: v.ID, Device: v.Device, Browser: v.Browser, LastActiveAt: timestamppb.New(v.LastActive), Current: v.Current})
	}
	return out, nil
}

func (s *Server) RevokeSession(ctx context.Context, r *pb.RevokeSessionRequest) (*pb.RevokeSessionResponse, error) {
	var current bool
	err := s.Sessions.WithSession(ctx, incoming(ctx, "session-token"), func(a app.SessionAccess) error {
		var err error
		current, err = a.Revoke(ctx, r.Id)
		return err
	})
	return &pb.RevokeSessionResponse{}, finish(ctx, current, err)
}

func finish(ctx context.Context, clear bool, err error) error {
	if err != nil {
		return rpcError(err)
	}
	if clear {
		return grpc.SetHeader(ctx, metadata.Pairs("clear-session", "1"))
	}
	return nil
}

func (s *Server) logout(ctx context.Context, all bool) error {
	err := s.Sessions.WithSession(ctx, incoming(ctx, "session-token"), func(a app.SessionAccess) error { return a.Logout(ctx, all) })
	return finish(ctx, true, err)
}
func (s *Server) Logout(ctx context.Context, _ *pb.LogoutRequest) (*pb.LogoutResponse, error) {
	return &pb.LogoutResponse{}, s.logout(ctx, false)
}
func (s *Server) LogoutAll(ctx context.Context, _ *pb.LogoutAllRequest) (*pb.LogoutAllResponse, error) {
	return &pb.LogoutAllResponse{}, s.logout(ctx, true)
}

func (s *Server) DeleteAccount(ctx context.Context, r *pb.DeleteAccountRequest) (*pb.DeleteAccountResponse, error) {
	err := s.Sessions.DeleteAccount(ctx, incoming(ctx, "session-token"), r.Password)
	return &pb.DeleteAccountResponse{}, finish(ctx, true, err)
}

func (s *Server) ListAuditEvents(ctx context.Context, r *pb.ListAuditEventsRequest) (*pb.ListAuditEventsResponse, error) {
	page, err := s.Sessions.ListAuditEvents(ctx, incoming(ctx, "session-token"), r.OrganizationId, int(r.PageSize), r.PageToken)
	if err != nil {
		return nil, rpcError(err)
	}
	out := &pb.ListAuditEventsResponse{NextPageToken: page.Next}
	for _, e := range page.Events {
		out.Events = append(out.Events, &pb.AuditEvent{Id: e.ID, OrganizationId: e.OrganizationID, ActorId: e.ActorID, Action: e.Action, ObjectType: e.ObjectType, ObjectId: e.ObjectID, OccurredAt: timestamppb.New(e.OccurredAt), Success: e.Success, ObjectVersion: e.ObjectVersion, LinkedScenarioId: e.LinkedScenarioID})
	}
	return out, nil
}
