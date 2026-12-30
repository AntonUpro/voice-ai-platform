package grpc

import (
	"context"

	pb "github.com/AntonUpro/voice-ai-platform/proto/gen/go/platform/v1"
	"github.com/AntonUpro/voice-ai-platform/services/platform/internal/voice/application"
	"github.com/AntonUpro/voice-ai-platform/services/platform/internal/voice/domain"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

type server struct {
	pb.UnimplementedVoiceServiceServer
	service *application.Service
}

func New(service *application.Service) pb.VoiceServiceServer { return &server{service: service} }

func rpcError(err error) error {
	var code codes.Code
	switch err {
	case application.ErrUnauthenticated:
		code = codes.Unauthenticated
	case domain.ErrDenied:
		code = codes.PermissionDenied
	case domain.ErrInvalid:
		code = codes.InvalidArgument
	case domain.ErrConflict:
		code = codes.AlreadyExists
	case domain.ErrClosed, domain.ErrOutOfOrder:
		code = codes.FailedPrecondition
	default:
		return status.Error(codes.Unavailable, application.ErrUnavailable.Error())
	}
	return status.Error(code, err.Error())
}

func caller(ctx context.Context, org string) application.Caller {
	return application.Caller{Organization: org, Authorization: metadata.ValueFromIncomingContext(ctx, "authorization")}
}

func sessionKey(ctx context.Context, k *pb.SessionKey) application.SessionKey {
	return application.SessionKey{Caller: caller(ctx, k.GetOrganizationId()), Session: k.GetSessionId(), Owner: k.GetOwnerId()}
}

func (s *server) Open(ctx context.Context, r *pb.OpenRequest) (*pb.OpenResponse, error) {
	result, err := s.service.Open(ctx, caller(ctx, r.GetOrganizationId()), r.GetAdmission(), r.GetOwnerId())
	if err != nil {
		return nil, rpcError(err)
	}
	return &pb.OpenResponse{
		CallId: result.CallID, SessionId: result.Session, ScenarioVersion: result.Version,
		ScenarioJson: result.Graph, Variables: result.Variables,
	}, nil
}

func (s *server) Append(ctx context.Context, r *pb.AppendRequest) (*pb.AppendResponse, error) {
	turn := domain.Turn{Text: r.GetText()}
	switch r.GetSpeaker() {
	case pb.Speaker_SPEAKER_AGENT:
		turn.Speaker = domain.Agent
	case pb.Speaker_SPEAKER_CALLER:
		turn.Speaker = domain.Caller
	}
	if err := s.service.Append(ctx, sessionKey(ctx, r.GetKey()), r.GetSequence(), turn); err != nil {
		return nil, rpcError(err)
	}
	return &pb.AppendResponse{}, nil
}

func (s *server) Finish(ctx context.Context, r *pb.FinishRequest) (*pb.FinishResponse, error) {
	outcome := domain.Outcome{
		Intent: r.GetIntent(), Reason: r.GetReason(), ModelFailed: r.GetModelFailed(),
		DialogueOutcome: r.GetDialogueOutcome(), TerminalNode: r.GetTerminalNode(),
	}
	if err := s.service.Finish(ctx, sessionKey(ctx, r.GetKey()), outcome); err != nil {
		return nil, rpcError(err)
	}
	return &pb.FinishResponse{}, nil
}
