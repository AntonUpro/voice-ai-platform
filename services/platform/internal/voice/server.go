// Package voice owns admission, transcripts and dialogue outcomes.
package voice

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"strings"
	"time"

	pb "github.com/AntonUpro/voice-ai-platform/proto/gen/go/platform/v1"
	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

type lookup struct {
	org, session string
	admission    [16]byte
	sequence     uint32
}

type turn struct{ speaker, text string }
type outcome struct {
	intent, reason string
	modelFailed    bool
}
type record struct {
	callID, version        string
	expires                time.Time
	revoked                bool
	session, owner, pinned string
	// For Append, the latest turn at or before the requested sequence.
	sequence uint32
	turn     turn
	outcome  outcome
}

// update serializes changes to one organization-scoped call.
type store interface {
	update(context.Context, lookup, func(*record) error) error
}
type server struct {
	pb.UnimplementedVoiceServiceServer
	db         store
	org, token string
}

func New(db *pgxpool.Pool, org, token string) pb.VoiceServiceServer {
	return &server{db: postgres{db}, org: org, token: token}
}

var (
	denied   = status.Error(codes.PermissionDenied, "voice session access denied")
	invalid  = status.Error(codes.InvalidArgument, "invalid voice request")
	conflict = status.Error(codes.AlreadyExists, "conflicting voice session write")
	closed   = status.Error(codes.FailedPrecondition, "session already finished")
)

func (s *server) authorize(ctx context.Context, org string) error {
	auth := metadata.ValueFromIncomingContext(ctx, "authorization")
	if s.token == "" || len(auth) != 1 || subtle.ConstantTimeCompare([]byte(auth[0]), []byte("Bearer "+s.token)) != 1 {
		return status.Error(codes.Unauthenticated, "service authentication required")
	}
	if org == "" || org != s.org {
		return denied
	}
	return nil
}

func (s *server) Open(ctx context.Context, r *pb.OpenRequest) (*pb.OpenResponse, error) {
	if err := s.authorize(ctx, r.OrganizationId); err != nil {
		return nil, err
	}
	if len(r.Admission) != 16 || [16]byte(r.Admission) == [16]byte{} || r.OwnerId == "" || len(r.OwnerId) > 128 {
		return nil, invalid
	}
	var reply *pb.OpenResponse
	err := s.db.update(ctx, lookup{org: r.OrganizationId, admission: [16]byte(r.Admission)}, func(c *record) error {
		if c.revoked || !time.Now().Before(c.expires) {
			return denied
		}
		if c.outcome.reason != "" {
			return closed
		}
		if c.session == "" {
			c.session = rand.Text()
			c.owner = r.OwnerId
			c.pinned = c.version
		} else if c.owner != r.OwnerId {
			return conflict
		}
		reply = &pb.OpenResponse{CallId: c.callID, SessionId: c.session, ScenarioVersion: c.pinned}
		return nil
	})
	return reply, err
}

func (s *server) owned(ctx context.Context, key *pb.SessionKey, seq uint32, change func(*record) error) error {
	if err := s.authorize(ctx, key.GetOrganizationId()); err != nil {
		return err
	}
	if key.SessionId == "" || key.OwnerId == "" {
		return invalid
	}
	return s.db.update(ctx, lookup{org: key.OrganizationId, session: key.SessionId, sequence: seq}, func(c *record) error {
		if key.OwnerId != c.owner {
			return denied
		}
		return change(c)
	})
}

func (s *server) Append(ctx context.Context, r *pb.AppendRequest) (*pb.AppendResponse, error) {
	err := s.owned(ctx, r.Key, r.Sequence, func(c *record) error {
		if r.Sequence == 0 || len(r.Text) > 8192 || strings.ContainsRune(r.Text, 0) {
			return invalid
		}
		t := turn{text: r.Text}
		switch r.Speaker {
		case pb.Speaker_SPEAKER_AGENT:
			t.speaker = "agent"
		case pb.Speaker_SPEAKER_CALLER:
			t.speaker = "caller"
		default:
			return invalid
		}
		if r.Sequence == c.sequence {
			if c.turn != t {
				return conflict
			}
			return nil
		}
		if c.outcome.reason != "" {
			return closed
		}
		if r.Sequence != c.sequence+1 {
			return status.Error(codes.FailedPrecondition, "turn out of order")
		}
		c.sequence, c.turn = r.Sequence, t
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &pb.AppendResponse{}, nil
}

func (s *server) Finish(ctx context.Context, r *pb.FinishRequest) (*pb.FinishResponse, error) {
	err := s.owned(ctx, r.Key, 0, func(c *record) error {
		switch r.Intent {
		case "", "yes", "no", "unknown":
		default:
			return invalid
		}
		switch r.Reason {
		case "completed", "disconnected", "silence", "canceled", "failed":
		default:
			return invalid
		}
		next := outcome{r.Intent, r.Reason, r.ModelFailed}
		if c.outcome.reason != "" && c.outcome != next {
			return conflict
		}
		c.outcome = next
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &pb.FinishResponse{}, nil
}
