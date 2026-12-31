package grpc

import (
	"context"

	pb "github.com/AntonUpro/voice-ai-platform/proto/gen/go/platform/v1"
	app "github.com/AntonUpro/voice-ai-platform/services/platform/internal/identity/application"
)

func organization(o app.Organization) *pb.Organization {
	return &pb.Organization{Id: o.ID, Name: o.Name, Timezone: o.Timezone, Role: string(o.Role), Status: o.Status}
}

func (s *Server) CreateOrganization(ctx context.Context, r *pb.CreateOrganizationRequest) (*pb.CreateOrganizationResponse, error) {
	o, err := s.Sessions.CreateOrganization(ctx, incoming(ctx, "session-token"), r.Name, r.Timezone)
	if err != nil {
		return nil, rpcError(err)
	}
	return &pb.CreateOrganizationResponse{Organization: organization(o)}, nil
}

func (s *Server) ListOrganizations(ctx context.Context, _ *pb.ListOrganizationsRequest) (*pb.ListOrganizationsResponse, error) {
	orgs, err := s.Sessions.ListOrganizations(ctx, incoming(ctx, "session-token"))
	if err != nil {
		return nil, rpcError(err)
	}
	out := &pb.ListOrganizationsResponse{}
	for _, o := range orgs {
		out.Organizations = append(out.Organizations, organization(o))
	}
	return out, nil
}

func (s *Server) GetOrganization(ctx context.Context, r *pb.GetOrganizationRequest) (*pb.GetOrganizationResponse, error) {
	o, err := s.Sessions.GetOrganization(ctx, incoming(ctx, "session-token"), r.OrganizationId)
	if err != nil {
		return nil, rpcError(err)
	}
	return &pb.GetOrganizationResponse{Organization: organization(o)}, nil
}

func (s *Server) UpdateOrganization(ctx context.Context, r *pb.UpdateOrganizationRequest) (*pb.UpdateOrganizationResponse, error) {
	o, err := s.Sessions.UpdateOrganization(ctx, incoming(ctx, "session-token"), r.OrganizationId, r.Name, r.Timezone)
	if err != nil {
		return nil, rpcError(err)
	}
	return &pb.UpdateOrganizationResponse{Organization: organization(o)}, nil
}
