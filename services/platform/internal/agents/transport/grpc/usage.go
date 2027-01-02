package grpc

import (
	"context"

	pb "github.com/AntonUpro/voice-ai-platform/proto/gen/go/platform/v1"
	app "github.com/AntonUpro/voice-ai-platform/services/platform/internal/agents/application"
)

func (s *Server) GetTestingUsage(ctx context.Context, r *pb.GetTestingUsageRequest) (*pb.GetTestingUsageResponse, error) {
	report, err := s.Service.TestingUsage(ctx, token(ctx), r.OrganizationId)
	if err != nil {
		return nil, rpcError(err)
	}
	l := report.Limits
	out := &pb.GetTestingUsageResponse{Limits: &pb.TestingLimits{Agents: &l.Agents, Scenarios: &l.Scenarios, Simulations: &l.Simulations, Characters: l.Characters, Tokens: l.Tokens}}
	for _, u := range report.Usage {
		out.Usage = append(out.Usage, &pb.TestingUsage{Purpose: u.Purpose, Model: u.Model, Unit: u.Unit, Quantity: u.Quantity, CostRub: u.CostRUB})
	}
	return out, nil
}

func (s *Server) UpdateTestingLimits(ctx context.Context, r *pb.UpdateTestingLimitsRequest) (*pb.UpdateTestingLimitsResponse, error) {
	l := r.Limits
	if l == nil || l.Agents == nil || l.Scenarios == nil || l.Simulations == nil {
		return nil, rpcError(app.ErrLimits)
	}
	err := s.Service.UpdateTestingLimits(ctx, token(ctx), r.OrganizationId, app.TestingLimits{Agents: *l.Agents, Scenarios: *l.Scenarios, Simulations: *l.Simulations, Characters: l.Characters, Tokens: l.Tokens})
	if err != nil {
		return nil, rpcError(err)
	}
	return &pb.UpdateTestingLimitsResponse{}, nil
}
