// Package application queues system messages and dispatches committed jobs.
package application

import (
	"context"
	"log/slog"
	"strings"
	"time"

	"github.com/AntonUpro/voice-ai-platform/services/platform/internal/mail/domain"
)

// Writer is bound to the transaction making the application change.
type Writer func(ctx context.Context, action domain.Action, m domain.Message, now, cutoff time.Time) error

type Outbox interface {
	// Claim returns nil when no job is due.
	Claim(context.Context, time.Time) (Attempt, error)
}

// An Attempt owns one job until completion or release.
type Attempt interface {
	Message() (domain.Message, int)
	Complete(context.Context, domain.Delivery, time.Time) error
	Release()
}

type Sender interface {
	Send(context.Context, domain.Message) error
}

type Queue struct {
	outbox   Outbox
	sender   Sender
	interval time.Duration
	now      func() time.Time
}

func New(outbox Outbox, sender Sender, interval time.Duration, now func() time.Time) *Queue {
	return &Queue{outbox: outbox, sender: sender, interval: interval, now: now}
}

// Enqueue requires the caller to roll back its transaction on any error.
func (q *Queue) Enqueue(ctx context.Context, reserveAndInsert Writer, action domain.Action, m domain.Message) error {
	m.To = strings.TrimSpace(m.To)
	if err := m.Validate(action); err != nil {
		return err
	}
	now := q.now()
	return reserveAndInsert(ctx, action, m, now, now.Add(-q.interval))
}

func (q *Queue) Process(ctx context.Context) (bool, error) {
	job, err := q.outbox.Claim(ctx, q.now())
	if err != nil || job == nil {
		return false, err
	}
	defer job.Release()
	m, attempts := job.Message()
	result := domain.Outcome(q.sender.Send(ctx, m), attempts)
	if ctx.Err() != nil {
		return true, ctx.Err()
	}
	return true, job.Complete(ctx, result, q.now())
}

func (q *Queue) Run(ctx context.Context, logger *slog.Logger) {
	for ctx.Err() == nil {
		found, err := q.Process(ctx)
		if err != nil && ctx.Err() == nil {
			// Sender and storage errors may echo sensitive message fields.
			logger.Error("mail queue unavailable")
		}
		if found && err == nil {
			continue
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(time.Second):
		}
	}
}
