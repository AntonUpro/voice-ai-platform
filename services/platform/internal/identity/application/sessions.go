package application

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"strings"
	"time"

	"github.com/AntonUpro/voice-ai-platform/services/platform/internal/identity/domain"
)

const (
	IdleTimeout     = 24 * time.Hour
	SessionLifetime = 30 * 24 * time.Hour
)

var (
	ErrUnauthorized    = errors.New("authentication required")
	ErrSessionNotFound = errors.New("session not found")
	ErrName            = errors.New("valid name required")
)

type Session struct {
	ID, Device, Browser string
	LastActive          time.Time
	Current             bool
}

type Login struct {
	Email, Device, Browser string
	Digest                 [32]byte
	Limit                  int
	Window                 time.Duration
}

// SessionAccess is scoped to the authenticated user for the transaction.
type SessionAccess interface {
	OrganizationAccess
	StaffAccess
	OwnMemberships(context.Context) ([]string, error)
	LockOrganization(context.Context, string) error
	DeleteAccount(context.Context) error
	AuditEvents(context.Context, string, int, string) ([]AuditEvent, error)
	Profile(context.Context) (Profile, error)
	Rename(context.Context, string) error
	List(context.Context) ([]Session, error)
	Revoke(context.Context, string) (bool, error)
	Logout(context.Context, bool) error
	ChangePassword(context.Context, func(string) (string, error)) error
}

type SessionRepository interface {
	// Login serializes failed attempt accounting and session creation per account.
	Login(context.Context, Login, func() time.Time, func(string) bool) error
	WithSession(context.Context, [32]byte, func() time.Time, func(SessionAccess) error) error
}

type Sessions struct {
	Repository SessionRepository
	Now        func() time.Time
	Limit      int
	Window     time.Duration
}

func (s *Sessions) Login(ctx context.Context, email, password, agent string) (string, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	if email == "" || strings.ContainsRune(email, 0) {
		return "", ErrUnauthorized
	}
	select {
	case hashing <- struct{}{}:
		defer func() { <-hashing }()
	case <-ctx.Done():
		return "", ctx.Err()
	}
	token := rand.Text()
	device, browser := clientInfo(agent)
	attempt := Login{Email: email, Device: device, Browser: browser, Digest: sha256.Sum256([]byte(token)), Limit: s.Limit, Window: s.Window}
	err := s.Repository.Login(ctx, attempt, s.Now, func(hash string) bool { return domain.MatchesPassword(password, hash) })
	if err != nil {
		return "", err
	}
	return token, nil
}

func clientInfo(agent string) (string, string) {
	device, browser := "Unknown", "Unknown"
	for _, os := range []string{"iPhone", "iPad", "Android", "Windows", "Macintosh", "Linux"} {
		if strings.Contains(agent, os) {
			device = os
			break
		}
	}
	for _, b := range []struct{ marker, name string }{
		{"Edg/", "Edge"}, {"OPR/", "Opera"}, {"Firefox/", "Firefox"}, {"FxiOS/", "Firefox"}, {"Chrome/", "Chrome"}, {"CriOS/", "Chrome"}, {"Safari/", "Safari"},
	} {
		if strings.Contains(agent, b.marker) {
			browser = b.name
			break
		}
	}
	return device, browser
}

func (s *Sessions) WithSession(ctx context.Context, token string, fn func(SessionAccess) error) error {
	digest, err := SessionDigest(token)
	if err != nil {
		return err
	}
	return s.Repository.WithSession(ctx, digest, s.Now, fn)
}

func SessionDigest(token string) ([32]byte, error) {
	if token == "" {
		return [32]byte{}, ErrUnauthorized
	}
	return sha256.Sum256([]byte(token)), nil
}

func (s *Sessions) Rename(ctx context.Context, token, name string) error {
	return s.WithSession(ctx, token, func(a SessionAccess) error {
		name = strings.TrimSpace(name)
		if name == "" || strings.ContainsRune(name, 0) {
			return ErrName
		}
		return a.Rename(ctx, name)
	})
}
