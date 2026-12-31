package grpc

import (
	"context"

	pb "github.com/AntonUpro/voice-ai-platform/proto/gen/go/platform/v1"
	app "github.com/AntonUpro/voice-ai-platform/services/platform/internal/identity/application"
	"google.golang.org/protobuf/types/known/timestamppb"
)

func transfer(t app.Transfer) *pb.OwnershipTransfer {
	if t.ID == "" {
		return nil
	}
	return &pb.OwnershipTransfer{Id: t.ID, RecipientId: t.RecipientID, ExpiresAt: timestamppb.New(t.Expires)}
}

func (s *Server) ProposeOwnershipTransfer(ctx context.Context, r *pb.ProposeOwnershipTransferRequest) (*pb.ProposeOwnershipTransferResponse, error) {
	t, err := s.Staff.ProposeOwnershipTransfer(ctx, incoming(ctx, "session-token"), r.OrganizationId, r.RecipientId, r.Password)
	return &pb.ProposeOwnershipTransferResponse{Transfer: transfer(t)}, rpcError(err)
}

func (s *Server) GetOwnershipTransfer(ctx context.Context, r *pb.GetOwnershipTransferRequest) (*pb.GetOwnershipTransferResponse, error) {
	t, err := s.Staff.GetOwnershipTransfer(ctx, incoming(ctx, "session-token"), r.OrganizationId)
	return &pb.GetOwnershipTransferResponse{Transfer: transfer(t)}, rpcError(err)
}

func (s *Server) AcceptOwnershipTransfer(ctx context.Context, r *pb.AcceptOwnershipTransferRequest) (*pb.AcceptOwnershipTransferResponse, error) {
	err := s.Staff.AcceptOwnershipTransfer(ctx, incoming(ctx, "session-token"), r.OrganizationId, r.TransferId)
	return &pb.AcceptOwnershipTransferResponse{}, rpcError(err)
}

func (s *Server) DeclineOwnershipTransfer(ctx context.Context, r *pb.DeclineOwnershipTransferRequest) (*pb.DeclineOwnershipTransferResponse, error) {
	err := s.Staff.DeclineOwnershipTransfer(ctx, incoming(ctx, "session-token"), r.OrganizationId, r.TransferId)
	return &pb.DeclineOwnershipTransferResponse{}, rpcError(err)
}

func (s *Server) RevokeOwnershipTransfer(ctx context.Context, r *pb.RevokeOwnershipTransferRequest) (*pb.RevokeOwnershipTransferResponse, error) {
	err := s.Staff.RevokeOwnershipTransfer(ctx, incoming(ctx, "session-token"), r.OrganizationId, r.TransferId)
	return &pb.RevokeOwnershipTransferResponse{}, rpcError(err)
}

func (s *Server) RequestOrganizationDeletion(ctx context.Context, r *pb.RequestOrganizationDeletionRequest) (*pb.RequestOrganizationDeletionResponse, error) {
	err := s.Staff.RequestOrganizationDeletion(ctx, incoming(ctx, "session-token"), r.OrganizationId, r.Name, r.Password)
	return &pb.RequestOrganizationDeletionResponse{}, rpcError(err)
}

func (s *Server) RestoreOrganization(ctx context.Context, r *pb.RestoreOrganizationRequest) (*pb.RestoreOrganizationResponse, error) {
	err := s.Staff.RestoreOrganization(ctx, incoming(ctx, "session-token"), r.OrganizationId)
	return &pb.RestoreOrganizationResponse{}, rpcError(err)
}
