package grpc

import (
	"context"
	"errors"
	"net/netip"
	"strings"

	pb "github.com/AntonUpro/voice-ai-platform/proto/gen/go/platform/v1"
	"github.com/AntonUpro/voice-ai-platform/services/platform/internal/identity/application"
	"github.com/AntonUpro/voice-ai-platform/services/platform/internal/identity/domain"
	mail "github.com/AntonUpro/voice-ai-platform/services/platform/internal/mail/domain"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

type Server struct {
	pb.UnimplementedIdentityServiceServer
	Staff        *application.Staff
	Registration *application.Registration
	Sessions     *application.Sessions
	Passwords    *application.Passwords
}

func (s *Server) Register(ctx context.Context, r *pb.RegisterRequest) (*pb.RegisterResponse, error) {
	// grpc-gateway appends RemoteAddr after all client-supplied values.
	values := metadata.ValueFromIncomingContext(ctx, "x-forwarded-for")
	if len(values) != 1 {
		return nil, status.Error(codes.InvalidArgument, "missing client address")
	}
	chain := values[0]
	ip, err := netip.ParseAddr(strings.TrimSpace(chain[strings.LastIndexByte(chain, ',')+1:]))
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, "invalid client address")
	}
	return &pb.RegisterResponse{}, rpcError(s.Registration.Register(ctx, ip, r.Name, r.Email, r.Password))
}

func (s *Server) VerifyEmail(ctx context.Context, r *pb.VerifyEmailRequest) (*pb.VerifyEmailResponse, error) {
	return &pb.VerifyEmailResponse{}, rpcError(s.Registration.VerifyEmail(ctx, r.Token))
}

func (s *Server) ResendVerification(ctx context.Context, r *pb.ResendVerificationRequest) (*pb.ResendVerificationResponse, error) {
	return &pb.ResendVerificationResponse{}, rpcError(s.Registration.ResendVerification(ctx, r.Email))
}

func rpcError(err error) error {
	switch {
	case errors.Is(err, application.ErrOwnsOrganization):
		return status.Error(codes.FailedPrecondition, err.Error())
	case errors.Is(err, application.ErrAuditPage):
		return status.Error(codes.InvalidArgument, err.Error())
	case errors.Is(err, application.ErrStaffNotFound), errors.Is(err, application.ErrTransferNotFound):
		return status.Error(codes.NotFound, err.Error())
	case errors.Is(err, application.ErrInvalidInvitation):
		return status.Error(codes.InvalidArgument, err.Error())
	case errors.Is(err, application.ErrAlreadyInvited):
		return status.Error(codes.AlreadyExists, err.Error())
	case errors.Is(err, application.ErrOrganizationNotFound):
		return status.Error(codes.NotFound, application.ErrOrganizationNotFound.Error())
	case errors.Is(err, application.ErrForbidden):
		return status.Error(codes.PermissionDenied, application.ErrForbidden.Error())
	case errors.Is(err, application.ErrSettings):
		return status.Error(codes.InvalidArgument, application.ErrSettings.Error())
	case errors.Is(err, application.ErrUnauthorized):
		return status.Error(codes.Unauthenticated, "authentication required")
	case errors.Is(err, application.ErrSessionNotFound):
		return status.Error(codes.NotFound, "session not found")
	case errors.Is(err, application.ErrName):
		return status.Error(codes.InvalidArgument, application.ErrName.Error())
	case err == nil:
		return nil
	case errors.Is(err, application.ErrRateLimited), errors.Is(err, mail.ErrRateLimited):
		return status.Error(codes.ResourceExhausted, "too many requests")
	case errors.Is(err, application.ErrResetLink), errors.Is(err, application.ErrCurrentPassword),
		errors.Is(err, domain.ErrPassword), errors.Is(err, application.ErrRegistration), errors.Is(err, application.ErrVerification):
		return status.Error(codes.InvalidArgument, err.Error())
	case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
		return status.FromContextError(err).Err()
	default:
		return status.Error(codes.Internal, "identity operation failed")
	}
}

func (s *Server) RequestPasswordReset(ctx context.Context, r *pb.RequestPasswordResetRequest) (*pb.RequestPasswordResetResponse, error) {
	return &pb.RequestPasswordResetResponse{}, rpcError(s.Passwords.RequestPasswordReset(ctx, r.Email))
}

func (s *Server) ResetPassword(ctx context.Context, r *pb.ResetPasswordRequest) (*pb.ResetPasswordResponse, error) {
	return &pb.ResetPasswordResponse{}, rpcError(s.Passwords.ResetPassword(ctx, r.Token, r.NewPassword))
}

func (s *Server) ChangePassword(ctx context.Context, r *pb.ChangePasswordRequest) (*pb.ChangePasswordResponse, error) {
	return &pb.ChangePasswordResponse{}, rpcError(s.Passwords.ChangePassword(ctx, incoming(ctx, "session-token"), r.CurrentPassword, r.NewPassword))
}
