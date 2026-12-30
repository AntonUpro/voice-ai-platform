package mail

import (
	"context"
	"errors"
	"net/textproto"
	"testing"
	"time"
)

type sendFunc func(context.Context, Message) error

func (f sendFunc) Send(ctx context.Context, m Message) error { return f(ctx, m) }

func TestDelivery(t *testing.T) {
	msg := Message{"test@example.invalid", "Проверка", "секрет"}
	var inbox []Message
	var failure error
	sender := sendFunc(func(_ context.Context, m Message) error {
		if failure != nil {
			return failure
		}
		inbox = append(inbox, m)
		return nil
	})
	q := New(nil, sender, time.Minute)
	failure = deliveryError(&textproto.Error{Code: 451, Msg: msg.Body})
	if failure != errUnavailable {
		t.Fatal("temporary error was not sanitized")
	}
	for i, want := range []time.Duration{time.Second, 2 * time.Second, 4 * time.Second} {
		if got := q.deliver(t.Context(), msg, i); got != (delivery{retryAfter: want}) {
			t.Fatal(got)
		}
	}
	failure = deliveryError(&textproto.Error{Code: 550, Msg: msg.Body})
	if failure != errRejected || q.deliver(t.Context(), msg, 0) != (delivery{}) {
		t.Fatal("permanent rejection")
	}
	failure = nil
	if !q.deliver(t.Context(), msg, 3).sent || len(inbox) != 1 || inbox[0] != msg {
		t.Fatal("missing message")
	}
}

func TestRejectUnsafeMail(t *testing.T) {
	s := SMTP{Address: "localhost:1025", From: "test@example.invalid", Username: "user", Password: "secret"}
	if s.Validate() == nil {
		t.Fatal("plaintext credentials accepted")
	}
	s.StartTLS = true
	if err := s.Validate(); err != nil {
		t.Fatal(err)
	}
	q := New(nil, s, time.Minute)
	for _, m := range []Message{
		{"a@example.invalid\r\nBcc: b@example.invalid", "test", "body"},
		{"a@example.invalid", "test\r\nBcc: b@example.invalid", "body"},
	} {
		if err := q.Enqueue(t.Context(), nil, VerifyEmail, m); err == nil || errors.Is(err, ErrRateLimited) {
			t.Fatal("header injection")
		}
	}
}
