package application

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"strings"
	"time"

	"github.com/AntonUpro/voice-ai-platform/services/platform/internal/identity/domain"
	mail "github.com/AntonUpro/voice-ai-platform/services/platform/internal/mail/application"
	message "github.com/AntonUpro/voice-ai-platform/services/platform/internal/mail/domain"
)

var (
	ErrResetLink       = errors.New("invalid or expired password reset link")
	ErrCurrentPassword = errors.New("incorrect current password")
)

type PasswordRepository interface {
	IssueReset(context.Context, Verification, time.Time, int, func(mail.Writer) error) error
	// ConsumeReset replaces the password and revokes all sessions atomically.
	ConsumeReset(context.Context, [32]byte, func() time.Time, func() string) error
}

type Passwords struct {
	Repository  PasswordRepository
	Sessions    *Sessions
	Queue       *mail.Queue
	Origin      string
	HourlyLimit int
	Blocklist   domain.Blocklist
	Now         func() time.Time
}

func (s *Passwords) RequestPasswordReset(ctx context.Context, email string) error {
	email = strings.ToLower(strings.TrimSpace(email))
	if !message.ValidAddress(email) {
		return ErrRegistration
	}
	token := rand.Text()
	now := s.Now()
	link := Verification{Email: email, Digest: sha256.Sum256([]byte(token)), Expires: now.Add(30 * time.Minute)}
	return s.Repository.IssueReset(ctx, link, now, s.HourlyLimit, func(write mail.Writer) error {
		return s.Queue.Enqueue(ctx, write, message.ResetPassword, message.Message{
			To: email, Subject: "Восстановление пароля", Body: "Задайте новый пароль в течение 30 минут по ссылке:\n" + s.Origin + "/reset-password#token=" + token,
		})
	})
}

// Acquire before opening a transaction, in the same order as login.
func withHashSlot(ctx context.Context, fn func() error) error {
	select {
	case hashing <- struct{}{}:
		defer func() { <-hashing }()
		return fn()
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (s *Passwords) ResetPassword(ctx context.Context, token, password string) error {
	if token == "" {
		return ErrResetLink
	}
	if err := s.Blocklist.Validate(password); err != nil {
		return err
	}
	return withHashSlot(ctx, func() error {
		return s.Repository.ConsumeReset(ctx, sha256.Sum256([]byte(token)), s.Now, func() string { return domain.HashPassword(password) })
	})
}

func (s *Passwords) ChangePassword(ctx context.Context, session, current, password string) error {
	return withHashSlot(ctx, func() error {
		return s.Sessions.WithSession(ctx, session, func(a SessionAccess) error {
			if err := s.Blocklist.Validate(password); err != nil {
				return err
			}
			return a.ChangePassword(ctx, func(hash string) (string, error) {
				if !domain.MatchesPassword(current, hash) {
					return "", ErrCurrentPassword
				}
				return domain.HashPassword(password), nil
			})
		})
	})
}
