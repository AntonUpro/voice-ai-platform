package application

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"net/netip"
	"strings"
	"time"

	"github.com/AntonUpro/voice-ai-platform/services/platform/internal/identity/domain"
	mail "github.com/AntonUpro/voice-ai-platform/services/platform/internal/mail/application"
	message "github.com/AntonUpro/voice-ai-platform/services/platform/internal/mail/domain"
)

var (
	ErrRegistration = errors.New("valid name and email required")
	ErrVerification = errors.New("invalid or expired verification link")
	ErrRateLimited  = errors.New("identity rate limited")
)

type Account struct{ Name, PasswordHash string }

type Verification struct {
	Email   string
	Digest  [32]byte
	Expires time.Time
}

type RegistrationRepository interface {
	Reserve(context.Context, netip.Addr, time.Time, int) error
	// Issue creates an account or, for nil account, replaces a pending verification.
	// The callback runs only when a new token was issued, in the same transaction.
	Issue(context.Context, *Account, Verification, func(mail.Writer) error) error
	Verify(context.Context, [32]byte, time.Time) error
}

type Registration struct {
	Repository  RegistrationRepository
	Queue       *mail.Queue
	Origin      string
	HourlyLimit int
	Blocklist   domain.Blocklist
	Now         func() time.Time
}

// Bound simultaneous Argon2 allocations independently of the number of IPs.
var hashing = make(chan struct{}, 2)

func (s *Registration) Register(ctx context.Context, ip netip.Addr, name, email, password string) error {
	name = strings.TrimSpace(name)
	email = strings.ToLower(strings.TrimSpace(email))
	if !ip.IsValid() || name == "" || strings.ContainsRune(name, 0) || !message.ValidAddress(email) {
		return ErrRegistration
	}
	if err := s.Repository.Reserve(ctx, ip.Unmap(), s.Now(), s.HourlyLimit); err != nil {
		return err
	}
	if err := s.Blocklist.Validate(password); err != nil {
		return err
	}
	select {
	case hashing <- struct{}{}:
	case <-ctx.Done():
		return ctx.Err()
	}
	hash := domain.HashPassword(password)
	<-hashing
	return s.issue(ctx, email, &Account{Name: name, PasswordHash: hash})
}

func (s *Registration) ResendVerification(ctx context.Context, email string) error {
	email = strings.ToLower(strings.TrimSpace(email))
	if !message.ValidAddress(email) {
		return ErrRegistration
	}
	return s.issue(ctx, email, nil)
}

func (s *Registration) issue(ctx context.Context, email string, account *Account) error {
	token := rand.Text()
	verification := Verification{Email: email, Digest: sha256.Sum256([]byte(token)), Expires: s.Now().Add(24 * time.Hour)}
	return s.Repository.Issue(ctx, account, verification, func(write mail.Writer) error {
		return s.Queue.Enqueue(ctx, write, message.VerifyEmail, message.Message{
			To: email, Subject: "Подтверждение email",
			Body: "Подтвердите email в течение 24 часов по ссылке:\n" + s.Origin + "/verify-email#token=" + token,
		})
	})
}

func (s *Registration) VerifyEmail(ctx context.Context, token string) error {
	if token == "" {
		return ErrVerification
	}
	return s.Repository.Verify(ctx, sha256.Sum256([]byte(token)), s.Now())
}
