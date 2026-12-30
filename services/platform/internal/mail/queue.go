// Package mail queues system messages in the caller's transaction and delivers
// committed messages from a background worker.
package mail

import (
	"context"
	"crypto/sha256"
	"errors"
	"log/slog"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Action string

const (
	VerifyEmail       Action = "verify_email"
	ResetPassword     Action = "reset_password"
	Invitation        Action = "invitation"
	OwnershipTransfer Action = "ownership_transfer"
)

var ErrRateLimited = errors.New("mail request rate limited")

type Message struct{ To, Subject, Body string }

type Sender interface {
	Send(context.Context, Message) error
}

type Queue struct {
	db       *pgxpool.Pool
	sender   Sender
	interval time.Duration
	now      func() time.Time
}

func New(db *pgxpool.Pool, sender Sender, interval time.Duration) *Queue {
	return &Queue{db: db, sender: sender, interval: interval, now: time.Now}
}

func (q *Queue) Check(ctx context.Context) error {
	var active bool
	if err := q.db.QueryRow(ctx, `SELECT row_security_active('mail_outbox') AND to_regclass('mail_limits') IS NOT NULL`).Scan(&active); err != nil || !active {
		return errors.New("mail outbox unavailable, check migration 006 and application role")
	}
	return nil
}

// Enqueue reserves the recipient/action limit and inserts a job atomically.
// The caller must roll back its application change on any error.
func (q *Queue) Enqueue(ctx context.Context, tx pgx.Tx, action Action, m Message) error {
	switch action {
	case VerifyEmail, ResetPassword, Invitation, OwnershipTransfer:
	default:
		return errors.New("invalid mail action")
	}
	m.To = strings.TrimSpace(m.To)
	if !validAddress(m.To) || m.Subject == "" || strings.ContainsAny(m.Subject, "\r\n") || m.Body == "" {
		return errors.New("invalid mail message")
	}
	key := sha256.Sum256([]byte(strings.ToLower(m.To)))
	now := q.now()
	tag, err := tx.Exec(ctx, `
  WITH accepted AS (
   INSERT INTO mail_limits (recipient_hash,action,requested_at) VALUES ($1,$2,$3)
   ON CONFLICT (recipient_hash,action) DO UPDATE SET requested_at=excluded.requested_at
   WHERE mail_limits.requested_at <= $4
   RETURNING 1
  )
  INSERT INTO mail_outbox (recipient,subject,body,created_at,available_at)
  SELECT $5,$6,$7,$3,$3 FROM accepted`, key[:], action, now, now.Add(-q.interval), m.To, m.Subject, m.Body)
	if err != nil {
		return errors.New("cannot enqueue system mail")
	}
	if tag.RowsAffected() == 0 {
		return ErrRateLimited
	}
	return nil
}

// Lock one row until SMTP accepts the message or the bounded attempt ends.
// Other workers skip the row. A crash releases the lock and rolls back the attempt.
func (q *Queue) process(ctx context.Context) (bool, error) {
	var found bool
	err := pgx.BeginFunc(ctx, q.db, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "SET LOCAL app.mail_dispatch = 'on'"); err != nil {
			return err
		}
		var id [16]byte
		var m Message
		var attempts int
		err := tx.QueryRow(ctx, `SELECT id,recipient,subject,body,attempts FROM mail_outbox
   WHERE sent_at IS NULL AND failed_at IS NULL AND available_at <= $1
   ORDER BY available_at,id LIMIT 1 FOR UPDATE SKIP LOCKED`, q.now()).Scan(&id, &m.To, &m.Subject, &m.Body, &attempts)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		found = true
		result := q.deliver(ctx, m, attempts)
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if result.retryAfter > 0 {
			_, err = tx.Exec(ctx, `UPDATE mail_outbox SET attempts=attempts+1,available_at=$2 WHERE id=$1`, id, q.now().Add(result.retryAfter))
			return err
		}
		_, err = tx.Exec(ctx, `UPDATE mail_outbox SET attempts=attempts+1,
   sent_at=CASE WHEN $2 THEN $3::timestamptz END,
   failed_at=CASE WHEN NOT $2 THEN $3::timestamptz END,
   recipient=NULL,subject=NULL,body=NULL WHERE id=$1`, id, result.sent, q.now())
		return err
	})
	return found, err
}

type delivery struct {
	sent       bool
	retryAfter time.Duration
}

func (q *Queue) deliver(ctx context.Context, m Message, attempts int) delivery {
	err := q.sender.Send(ctx, m)
	switch {
	case err == nil:
		return delivery{sent: true}
	case errors.Is(err, errRejected):
		return delivery{}
	default:
		return delivery{retryAfter: time.Second << min(attempts, 9)}
	}
}

func (q *Queue) Run(ctx context.Context, logger *slog.Logger) {
	for ctx.Err() == nil {
		found, err := q.process(ctx)
		if err != nil && ctx.Err() == nil {
			// SMTP responses and PostgreSQL errors may echo sensitive message fields.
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
