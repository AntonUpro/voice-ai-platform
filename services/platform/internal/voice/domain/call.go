package domain

import (
	"errors"
	"time"

	"github.com/AntonUpro/voice-ai-platform/internal/dialogue"
	"github.com/AntonUpro/voice-ai-platform/internal/transcript"
)

var (
	ErrDenied     = errors.New("voice session access denied")
	ErrInvalid    = errors.New("invalid voice request")
	ErrConflict   = errors.New("conflicting voice session write")
	ErrClosed     = errors.New("session already finished")
	ErrOutOfOrder = errors.New("turn out of order")
)

const (
	Agent  = "agent"
	Caller = "caller"
)

type Turn struct{ Speaker, Text string }

type Outcome struct {
	Intent, Reason                string
	ModelFailed                   bool
	DialogueOutcome, TerminalNode string
}

type Call struct {
	CallID, Version        string
	Graph                  []byte
	Variables              map[string]string
	Expires                time.Time
	Revoked                bool
	Session, Owner, Pinned string
	// For Append, the latest turn at or before the requested sequence.
	Sequence uint32
	Turn     Turn
	Outcome  Outcome
	Result   *dialogue.Result
}

func (c *Call) Open(owner string, now time.Time, newID func() string) error {
	if c.Revoked || !now.Before(c.Expires) {
		return ErrDenied
	}
	if c.Outcome.Reason != "" {
		return ErrClosed
	}
	if c.Session == "" {
		c.Session, c.Owner, c.Pinned = newID(), owner, c.Version
	} else if c.Owner != owner {
		return ErrConflict
	}
	return nil
}

func (c *Call) Append(sequence uint32, turn Turn) error {
	if sequence == 0 || !transcript.ValidText(turn.Text) || (turn.Speaker != Agent && turn.Speaker != Caller) {
		return ErrInvalid
	}
	if sequence == c.Sequence {
		if c.Turn != turn {
			return ErrConflict
		}
		return nil
	}
	if c.Outcome.Reason != "" {
		return ErrClosed
	}
	if sequence != c.Sequence+1 {
		return ErrOutOfOrder
	}
	c.Sequence, c.Turn = sequence, turn
	return nil
}

func (c *Call) Finish(next Outcome) error {
	switch next.Intent {
	case "", "yes", "no", "unknown":
	default:
		return ErrInvalid
	}
	switch next.Reason {
	case "completed", "disconnected", "silence", "canceled", "failed":
	default:
		return ErrInvalid
	}
	if c.Outcome.Reason != "" {
		if c.Outcome != next {
			return ErrConflict
		}
		return nil
	}
	switch dialogue.Outcome(next.DialogueOutcome) {
	case "": // Older gateways, or a call interrupted before any decision.
		if next.TerminalNode != "" {
			return ErrInvalid
		}
	case dialogue.Finished:
		scenario := c.pinnedScenario()
		if next.Intent == "" || scenario == nil || !scenario.IsTerminal(next.TerminalNode) {
			return ErrInvalid
		}
		c.Result = scenario.Result(next.TerminalNode)
	case dialogue.MaxStepsReached, dialogue.MaxClarificationsReached:
		if next.TerminalNode != "" || next.Intent != "unknown" {
			return ErrInvalid
		}
	default:
		return ErrInvalid
	}
	c.Outcome = next
	return nil
}

// The caller cannot select a version at Finish. The database binds the graph
// to the immutable version pinned during Open.
func (c *Call) pinnedScenario() *dialogue.Scenario {
	if c.Pinned == "order-v1" {
		return dialogue.Order()
	}
	scenario, err := dialogue.Load(c.Graph, c.Variables)
	if err != nil {
		return nil
	}
	return scenario
}
