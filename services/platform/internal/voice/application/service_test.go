package application

import (
	"context"
	"testing"
	"time"

	"github.com/AntonUpro/voice-ai-platform/services/platform/internal/voice/domain"
)

const org = "11111111-1111-4111-8111-111111111111"

func TestAuthorizationBeforeLookup(t *testing.T) {
	service := New(nil, org, "test")
	for _, tc := range []struct {
		auth []string
		want error
	}{
		{nil, ErrUnauthenticated},
		{[]string{"Bearer test", "Bearer test"}, ErrUnauthenticated},
		{[]string{"Bearer other"}, ErrUnauthenticated},
		{[]string{"Bearer test"}, domain.ErrDenied},
	} {
		key := SessionKey{Caller: Caller{Organization: "22222222-2222-4222-8222-222222222222", Authorization: tc.auth}, Session: "s", Owner: "owner"}
		if err := service.Append(t.Context(), key, 1, domain.Turn{Speaker: domain.Agent}); err != tc.want {
			t.Fatalf("auth %v: %v", tc.auth, err)
		}
	}
}

type failedCommit struct{}

func (failedCommit) Update(_ context.Context, _ Lookup, change func(*domain.Call) error) error {
	if err := change(&domain.Call{Expires: time.Now().Add(time.Hour), Version: "order-v1"}); err != nil {
		return err
	}
	return ErrUnavailable
}

func TestOpenWithFailedCommit(t *testing.T) {
	service := New(failedCommit{}, org, "test")
	id := [16]byte{1}
	result, err := service.Open(t.Context(), Caller{Organization: org, Authorization: []string{"Bearer test"}}, id[:], "owner")
	if err != ErrUnavailable || result.Session != "" {
		t.Fatalf("uncommitted session: %+v, %v", result, err)
	}
}
