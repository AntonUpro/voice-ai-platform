package grpc

import (
	"context"
	"errors"

	pb "github.com/AntonUpro/voice-ai-platform/proto/gen/go/platform/v1"
	app "github.com/AntonUpro/voice-ai-platform/services/platform/internal/agents/application"
	"github.com/AntonUpro/voice-ai-platform/services/platform/internal/agents/domain"
	identity "github.com/AntonUpro/voice-ai-platform/services/platform/internal/identity/application"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"
)

type Server struct {
	pb.UnimplementedAgentServiceServer
	Service app.Service
}

func token(ctx context.Context) string {
	values := metadata.ValueFromIncomingContext(ctx, "session-token")
	if len(values) != 1 {
		return ""
	}
	return values[0]
}

func rpcError(err error) error {
	switch {
	case errors.Is(err, identity.ErrUnauthorized):
		return status.Error(codes.Unauthenticated, "authentication required")
	case errors.Is(err, identity.ErrForbidden):
		return status.Error(codes.PermissionDenied, "insufficient permissions")
	case errors.Is(err, identity.ErrOrganizationNotFound), errors.Is(err, app.ErrNotFound):
		return status.Error(codes.NotFound, "agent or organization not found")
	case errors.Is(err, app.ErrLimit), errors.Is(err, app.ErrAgentLimit):
		return status.Error(codes.ResourceExhausted, err.Error())
	case errors.Is(err, app.ErrLimits):
		return status.Error(codes.InvalidArgument, app.ErrLimits.Error())
	case errors.Is(err, app.ErrDuplicatePreview):
		return status.Error(codes.AlreadyExists, app.ErrDuplicatePreview.Error())
	case errors.Is(err, app.ErrPreview):
		return status.Error(codes.Unavailable, app.ErrPreview.Error())
	case errors.Is(err, app.ErrPhrase):
		return status.Error(codes.InvalidArgument, app.ErrPhrase.Error())
	case errors.Is(err, app.ErrSample):
		return status.Error(codes.NotFound, app.ErrSample.Error())
	case errors.Is(err, app.ErrState):
		return status.Error(codes.FailedPrecondition, app.ErrState.Error())
	case errors.Is(err, app.ErrConflict):
		return status.Error(codes.Aborted, app.ErrConflict.Error())
	case errors.Is(err, app.ErrSpeech):
		return status.Error(codes.InvalidArgument, app.ErrSpeech.Error())
	case errors.Is(err, app.ErrInvalid):
		return status.Error(codes.InvalidArgument, app.ErrInvalid.Error())
	default:
		return status.Error(codes.Internal, "agent operation failed")
	}
}

func behavior(b *pb.AgentBehavior) domain.Behavior {
	if b == nil {
		return domain.Behavior{}
	}
	return domain.Behavior{AllowInterruption: b.AllowInterruption, ResponseTimeoutSeconds: b.ResponseTimeoutSeconds,
		MaxDurationMinutes: b.MaxDurationMinutes, ClassificationContext: b.ClassificationContext}
}

func behaviorMessage(b domain.Behavior) *pb.AgentBehavior {
	return &pb.AgentBehavior{AllowInterruption: b.AllowInterruption, ResponseTimeoutSeconds: b.ResponseTimeoutSeconds,
		MaxDurationMinutes: b.MaxDurationMinutes, ClassificationContext: b.ClassificationContext}
}

func agent(a app.Agent) *pb.Agent {
	out := &pb.Agent{Id: a.ID, ScenarioCount: a.ScenarioCount, Title: a.Title, Description: a.Description, Name: a.Name, Speech: speechMessage(a.Speech), Behavior: behaviorMessage(a.Behavior), Status: "draft"}
	if a.Revision > 0 {
		out.Revision = a.Revision
		out.UpdatedAt = timestamppb.New(a.UpdatedAt)
		out.UpdatedBy = a.UpdatedBy
	}
	if v := a.Published; v != nil {
		out.Status = "published"
		if a.Archived {
			out.Status = "archived"
		}
		out.Published = version(v)
		if a.Revision > 0 {
			changed := a.HasUnpublishedChanges()
			out.HasUnpublishedChanges = &changed
		}
	}
	return out
}

func (s *Server) PublishAgent(ctx context.Context, r *pb.PublishAgentRequest) (*pb.PublishAgentResponse, error) {
	a, err := s.Service.Publish(ctx, token(ctx), r.OrganizationId, r.AgentId, r.ExpectedRevision, r.Comment)
	if err != nil {
		return nil, rpcError(err)
	}
	return &pb.PublishAgentResponse{Agent: agent(a)}, nil
}

func (s *Server) ListAgents(ctx context.Context, r *pb.ListAgentsRequest) (*pb.ListAgentsResponse, error) {
	agents, err := s.Service.List(ctx, token(ctx), r.OrganizationId, r.Archived)
	if err != nil {
		return nil, rpcError(err)
	}
	out := &pb.ListAgentsResponse{}
	for _, a := range agents {
		out.Agents = append(out.Agents, agent(a))
	}
	return out, nil
}

func (s *Server) GetAgent(ctx context.Context, r *pb.GetAgentRequest) (*pb.GetAgentResponse, error) {
	a, err := s.Service.Get(ctx, token(ctx), r.OrganizationId, r.AgentId)
	if err != nil {
		return nil, rpcError(err)
	}
	return &pb.GetAgentResponse{Agent: agent(a), Compatible: s.Service.Compatible(r.OrganizationId, a)}, nil
}

func (s *Server) CreateAgent(ctx context.Context, r *pb.CreateAgentRequest) (*pb.CreateAgentResponse, error) {
	a, err := s.Service.Save(ctx, token(ctx), r.OrganizationId, app.Agent{
		Title: r.Title, Name: r.Name,
		Speech: speech(r.Speech), Behavior: behavior(r.Behavior), Description: r.Description,
	})
	if err != nil {
		return nil, rpcError(err)
	}
	return &pb.CreateAgentResponse{Agent: agent(a)}, nil
}

func (s *Server) UpdateAgent(ctx context.Context, r *pb.UpdateAgentRequest) (*pb.UpdateAgentResponse, error) {
	if r.AgentId == "" {
		return nil, rpcError(app.ErrInvalid)
	}
	a, err := s.Service.Save(ctx, token(ctx), r.OrganizationId, app.Agent{
		ID: r.AgentId, Title: r.Title, Name: r.Name,
		Speech: speech(r.Speech), Behavior: behavior(r.Behavior), Description: r.Description, Revision: r.ExpectedRevision,
	})
	if err != nil {
		return nil, rpcError(err)
	}
	return &pb.UpdateAgentResponse{Agent: agent(a)}, nil
}

func version(v *app.Version) *pb.AgentVersion {
	return &pb.AgentVersion{Number: v.Number, Name: v.Name, Speech: speechMessage(v.Speech), Behavior: behaviorMessage(v.Behavior),
		PublishedAt: timestamppb.New(v.PublishedAt), Author: v.Author, Comment: v.Comment}
}

func (s *Server) GetAgentVersion(ctx context.Context, r *pb.GetAgentVersionRequest) (*pb.GetAgentVersionResponse, error) {
	v, err := s.Service.Version(ctx, token(ctx), r.OrganizationId, r.AgentId, r.Number)
	if err != nil {
		return nil, rpcError(err)
	}
	return &pb.GetAgentVersionResponse{Version: version(&v)}, nil
}

func (s *Server) RestoreAgentVersion(ctx context.Context, r *pb.RestoreAgentVersionRequest) (*pb.RestoreAgentVersionResponse, error) {
	draft, err := s.Service.Restore(ctx, token(ctx), r.OrganizationId, r.AgentId, r.Number, r.ExpectedRevision)
	if err != nil {
		return nil, rpcError(err)
	}
	return &pb.RestoreAgentVersionResponse{Agent: agent(draft)}, nil
}

func (s *Server) SetAgentArchived(ctx context.Context, r *pb.SetAgentArchivedRequest) (*pb.SetAgentArchivedResponse, error) {
	if r.Archived == nil {
		return nil, rpcError(app.ErrInvalid)
	}
	if err := s.Service.SetArchived(ctx, token(ctx), r.OrganizationId, r.AgentId, *r.Archived); err != nil {
		return nil, rpcError(err)
	}
	return &pb.SetAgentArchivedResponse{}, nil
}

func (s *Server) DeleteAgent(ctx context.Context, r *pb.DeleteAgentRequest) (*pb.DeleteAgentResponse, error) {
	if err := s.Service.Delete(ctx, token(ctx), r.OrganizationId, r.AgentId, r.ExpectedRevision); err != nil {
		return nil, rpcError(err)
	}
	return &pb.DeleteAgentResponse{}, nil
}
