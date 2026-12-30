package smtp

import (
	"net/textproto"
	"testing"

	"github.com/AntonUpro/voice-ai-platform/services/platform/internal/mail/domain"
)

func TestDeliveryError(t *testing.T) {
	for code, want := range map[int]error{451: errUnavailable, 550: domain.ErrRejected} {
		if got := deliveryError(&textproto.Error{Code: code, Msg: "secret"}); got != want {
			t.Errorf("%d: unsanitized or wrong error", code)
		}
	}
}

func TestRejectUnsafeMail(t *testing.T) {
	s := Sender{Address: "localhost:1025", From: "test@example.invalid", Username: "user", Password: "secret"}
	if s.Validate() == nil {
		t.Fatal("plaintext credentials accepted")
	}
	s.StartTLS = true
	if err := s.Validate(); err != nil {
		t.Fatal(err)
	}
}
