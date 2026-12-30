package grpc

import (
	"context"
	"errors"
	"testing"

	pb "github.com/AntonUpro/voice-ai-platform/proto/gen/go/platform/v1"
	"github.com/AntonUpro/voice-ai-platform/services/platform/internal/voice/application"
	"github.com/AntonUpro/voice-ai-platform/services/platform/internal/voice/domain"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

type unavailable struct{}

func (unavailable) Update(context.Context, application.Lookup, func(*domain.Call) error) error {
	return errors.New("internal storage details")
}

func TestAppendHidesStorageFailure(t *testing.T) {
	const org = "11111111-1111-4111-8111-111111111111"
	s := New(application.New(unavailable{}, org, "test"))
	ctx := metadata.NewIncomingContext(t.Context(), metadata.Pairs("authorization", "Bearer test"))
	reply, err := s.Append(ctx, &pb.AppendRequest{
		Key:      &pb.SessionKey{OrganizationId: org, SessionId: "session", OwnerId: "owner"},
		Sequence: 1, Speaker: pb.Speaker_SPEAKER_AGENT, Text: "Заказ?",
	})
	if reply != nil || status.Code(err) != codes.Unavailable || status.Convert(err).Message() != "voice storage unavailable" {
		t.Fatalf("unexpected response %v, %v", reply, err)
	}
}
