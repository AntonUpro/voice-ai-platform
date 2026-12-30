package application

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"errors"
	"time"

	"github.com/AntonUpro/voice-ai-platform/internal/organization"
	"github.com/AntonUpro/voice-ai-platform/services/platform/internal/voice/domain"
)

var (
	ErrUnauthenticated = errors.New("service authentication required")
	ErrUnavailable     = errors.New("voice storage unavailable")
)

// Lookup selects one call by admission or session and the data needed under lock.
type Lookup struct {
	Organization, Session string
	Admission             [16]byte
	Sequence              uint32
	LoadScenario          bool
}

type Repository interface {
	// Update locks the call, applies change once and commits only on success.
	Update(ctx context.Context, key Lookup, change func(*domain.Call) error) error
}

type Service struct {
	calls       Repository
	org, bearer string
}

func New(calls Repository, org, token string) *Service {
	s := &Service{calls: calls, org: org}
	if token != "" {
		s.bearer = "Bearer " + token
	}
	return s
}

type Caller struct {
	Organization  string
	Authorization []string
}

func (s *Service) authorize(c Caller) error {
	if s.bearer == "" || len(c.Authorization) != 1 || subtle.ConstantTimeCompare([]byte(c.Authorization[0]), []byte(s.bearer)) != 1 {
		return ErrUnauthenticated
	}
	if c.Organization != s.org || !organization.ValidID(c.Organization) {
		return domain.ErrDenied
	}
	return nil
}

type Opened struct {
	CallID, Session, Version string
	Graph                    []byte
	Variables                map[string]string
}

func (s *Service) Open(ctx context.Context, caller Caller, admission []byte, owner string) (Opened, error) {
	if err := s.authorize(caller); err != nil {
		return Opened{}, err
	}
	if len(admission) != 16 || [16]byte(admission) == [16]byte{} || owner == "" || len(owner) > 128 {
		return Opened{}, domain.ErrInvalid
	}
	var result Opened
	key := Lookup{Organization: caller.Organization, Admission: [16]byte(admission), LoadScenario: true}
	err := s.calls.Update(ctx, key, func(c *domain.Call) error {
		if err := c.Open(owner, time.Now(), rand.Text); err != nil {
			return err
		}
		result = Opened{CallID: c.CallID, Session: c.Session, Version: c.Pinned, Graph: c.Graph, Variables: c.Variables}
		return nil
	})
	if err != nil {
		return Opened{}, err
	}
	return result, nil
}

type SessionKey struct {
	Caller
	Session, Owner string
}

func (s *Service) authorizeSession(key SessionKey) error {
	if err := s.authorize(key.Caller); err != nil {
		return err
	}
	if key.Session == "" || key.Owner == "" {
		return domain.ErrInvalid
	}
	return nil
}

func (s *Service) Append(ctx context.Context, key SessionKey, sequence uint32, turn domain.Turn) error {
	if err := s.authorizeSession(key); err != nil {
		return err
	}
	lookup := Lookup{Organization: key.Organization, Session: key.Session, Sequence: sequence}
	owner := key.Owner
	return s.calls.Update(ctx, lookup, func(c *domain.Call) error {
		if owner != c.Owner {
			return domain.ErrDenied
		}
		return c.Append(sequence, turn)
	})
}

func (s *Service) Finish(ctx context.Context, key SessionKey, outcome domain.Outcome) error {
	if err := s.authorizeSession(key); err != nil {
		return err
	}
	lookup := Lookup{Organization: key.Organization, Session: key.Session, LoadScenario: outcome.TerminalNode != ""}
	owner := key.Owner
	return s.calls.Update(ctx, lookup, func(c *domain.Call) error {
		if owner != c.Owner {
			return domain.ErrDenied
		}
		return c.Finish(outcome)
	})
}
