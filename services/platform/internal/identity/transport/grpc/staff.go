package grpc

import (
	"context"

	pb "github.com/AntonUpro/voice-ai-platform/proto/gen/go/platform/v1"
	app "github.com/AntonUpro/voice-ai-platform/services/platform/internal/identity/application"
	"github.com/AntonUpro/voice-ai-platform/services/platform/internal/identity/domain"
	"google.golang.org/protobuf/types/known/timestamppb"
)

func invitation(i app.Invitation) *pb.Invitation {
	return &pb.Invitation{Id: i.ID, OrganizationId: i.OrganizationID, OrganizationName: i.OrganizationName, Email: i.Email, Role: string(i.Role), ExpiresAt: timestamppb.New(i.Expires)}
}

func (s *Server) ListMembers(ctx context.Context, r *pb.ListMembersRequest) (*pb.ListMembersResponse, error) {
	result, err := s.Staff.ListMembers(ctx, incoming(ctx, "session-token"), r.OrganizationId)
	if err != nil {
		return nil, rpcError(err)
	}
	out := &pb.ListMembersResponse{}
	for _, m := range result {
		out.Members = append(out.Members, &pb.Member{UserId: m.UserID, Name: m.Name, Email: m.Email, Role: string(m.Role)})
	}
	return out, nil
}

func (s *Server) ListInvitations(ctx context.Context, r *pb.ListInvitationsRequest) (*pb.ListInvitationsResponse, error) {
	result, err := s.Staff.ListInvitations(ctx, incoming(ctx, "session-token"), r.OrganizationId)
	if err != nil {
		return nil, rpcError(err)
	}
	out := &pb.ListInvitationsResponse{}
	for _, i := range result {
		out.Invitations = append(out.Invitations, invitation(i))
	}
	return out, nil
}

func (s *Server) ListIncomingInvitations(ctx context.Context, r *pb.ListIncomingInvitationsRequest) (*pb.ListIncomingInvitationsResponse, error) {
	result, err := s.Staff.ListIncomingInvitations(ctx, incoming(ctx, "session-token"))
	if err != nil {
		return nil, rpcError(err)
	}
	out := &pb.ListIncomingInvitationsResponse{}
	for _, i := range result {
		out.Invitations = append(out.Invitations, invitation(i))
	}
	return out, nil
}

func (s *Server) CreateInvitation(ctx context.Context, r *pb.CreateInvitationRequest) (*pb.CreateInvitationResponse, error) {
	result, err := s.Staff.CreateInvitation(ctx, incoming(ctx, "session-token"), r.OrganizationId, r.Email, domain.Role(r.Role))
	if err != nil {
		return nil, rpcError(err)
	}
	out := &pb.CreateInvitationResponse{}
	out.Invitation = invitation(result)
	return out, nil
}

func (s *Server) ResendInvitation(ctx context.Context, r *pb.ResendInvitationRequest) (*pb.ResendInvitationResponse, error) {
	result, err := s.Staff.ResendInvitation(ctx, incoming(ctx, "session-token"), r.OrganizationId, r.InvitationId)
	if err != nil {
		return nil, rpcError(err)
	}
	out := &pb.ResendInvitationResponse{}
	out.Invitation = invitation(result)
	return out, nil
}

func (s *Server) RevokeInvitation(ctx context.Context, r *pb.RevokeInvitationRequest) (*pb.RevokeInvitationResponse, error) {
	err := s.Staff.RevokeInvitation(ctx, incoming(ctx, "session-token"), r.OrganizationId, r.InvitationId)
	return &pb.RevokeInvitationResponse{}, rpcError(err)
}

func (s *Server) AcceptInvitation(ctx context.Context, r *pb.AcceptInvitationRequest) (*pb.AcceptInvitationResponse, error) {
	err := s.Staff.AcceptInvitation(ctx, incoming(ctx, "session-token"), r.OrganizationId, r.InvitationId, r.Token)
	return &pb.AcceptInvitationResponse{}, rpcError(err)
}

func (s *Server) ChangeMemberRole(ctx context.Context, r *pb.ChangeMemberRoleRequest) (*pb.ChangeMemberRoleResponse, error) {
	err := s.Staff.ChangeMemberRole(ctx, incoming(ctx, "session-token"), r.OrganizationId, r.UserId, domain.Role(r.Role))
	return &pb.ChangeMemberRoleResponse{}, rpcError(err)
}

func (s *Server) RemoveMember(ctx context.Context, r *pb.RemoveMemberRequest) (*pb.RemoveMemberResponse, error) {
	err := s.Staff.RemoveMember(ctx, incoming(ctx, "session-token"), r.OrganizationId, r.UserId)
	return &pb.RemoveMemberResponse{}, rpcError(err)
}

func (s *Server) LeaveOrganization(ctx context.Context, r *pb.LeaveOrganizationRequest) (*pb.LeaveOrganizationResponse, error) {
	err := s.Staff.LeaveOrganization(ctx, incoming(ctx, "session-token"), r.OrganizationId)
	return &pb.LeaveOrganizationResponse{}, rpcError(err)
}
