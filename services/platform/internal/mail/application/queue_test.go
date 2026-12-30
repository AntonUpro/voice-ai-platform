package application

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/AntonUpro/voice-ai-platform/services/platform/internal/mail/domain"
)

func TestRejectUnsafeMail(t *testing.T) {
	q := New(nil, nil, time.Minute, time.Now)
	for _, m := range []domain.Message{
		{To: "a@example.invalid\r\nBcc: b@example.invalid", Subject: "test", Body: "body"},
		{To: "a@example.invalid", Subject: "test\r\nBcc: b@example.invalid", Body: "body"},
	} {
		if err := q.Enqueue(t.Context(), nil, domain.VerifyEmail, m); err == nil || errors.Is(err, domain.ErrRateLimited) {
			t.Fatal("header injection")
		}
	}
}

func TestEnqueue(t *testing.T) {
	now := time.Now()
	q := New(nil, nil, time.Minute, func() time.Time { return now })
	msg := domain.Message{To: " User@example.invalid ", Subject: "test", Body: "body"}
	write := func(_ context.Context, action domain.Action, m domain.Message, at, cutoff time.Time) error {
		if action != domain.Invitation || m.To != "User@example.invalid" || m.Subject != msg.Subject || m.Body != msg.Body || at != now || cutoff != now.Add(-time.Minute) {
			t.Fatal("wrong reservation or message")
		}
		return domain.ErrRateLimited
	}
	if err := q.Enqueue(t.Context(), write, domain.Invitation, msg); !errors.Is(err, domain.ErrRateLimited) {
		t.Fatal(err)
	}
	if err := q.Enqueue(t.Context(), nil, "unknown", msg); err == nil {
		t.Fatal("accepted unknown action")
	}
}
