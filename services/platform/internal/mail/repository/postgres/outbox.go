package postgres

import (
	"context"
	"crypto/sha256"
	"errors"
	"strings"
	"time"

	"github.com/AntonUpro/voice-ai-platform/services/platform/internal/mail/application"
	"github.com/AntonUpro/voice-ai-platform/services/platform/internal/mail/domain"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Outbox struct{ db *pgxpool.Pool }

func New(db *pgxpool.Pool) *Outbox { return &Outbox{db: db} }

func (q *Outbox) Check(ctx context.Context) error {
	var active bool
	if err := q.db.QueryRow(ctx, `SELECT row_security_active('mail_outbox') AND to_regclass('mail_limits') IS NOT NULL`).Scan(&active); err != nil || !active {
		return errors.New("mail outbox unavailable, check migration 006 and application role")
	}
	return nil
}

// InTx binds both the limit and the job to the caller's transaction.
func InTx(tx pgx.Tx) application.Writer {
	return writer{tx: tx}.reserveAndInsert
}

// ReserveOnly applies the same resend interval without mailing an unknown address.
func ReserveOnly(tx pgx.Tx) application.Writer {
	return writer{tx: tx, reserveOnly: true}.reserveAndInsert
}

type writer struct {
	tx          pgx.Tx
	reserveOnly bool
}

func (w writer) reserveAndInsert(ctx context.Context, action domain.Action, m domain.Message, now, cutoff time.Time) error {
	key := sha256.Sum256([]byte(strings.ToLower(m.To)))

	var accepted bool
	err := w.tx.QueryRow(ctx, `
  WITH accepted AS (
   INSERT INTO mail_limits (recipient_hash,action,requested_at) VALUES ($1,$2,$3)
   ON CONFLICT (recipient_hash,action) DO UPDATE SET requested_at=excluded.requested_at
   WHERE mail_limits.requested_at <= $4
   RETURNING 1
  ), queued AS (
  INSERT INTO mail_outbox (recipient,subject,body,created_at,available_at)
  SELECT $5,$6,$7,$3,$3 FROM accepted WHERE NOT $8::boolean
  ) SELECT EXISTS (SELECT FROM accepted)`, key[:], action, now, cutoff, m.To, m.Subject, m.Body, w.reserveOnly).Scan(&accepted)
	if err != nil {
		return errors.New("cannot enqueue system mail")
	}
	if !accepted {
		return domain.ErrRateLimited
	}
	return nil
}

type attempt struct {
	tx       pgx.Tx
	id       [16]byte
	message  domain.Message
	attempts int
}

// Keep the lock through the bounded send. A worker crash rolls back
// the attempt and makes the same job immediately available again.
func (q *Outbox) Claim(ctx context.Context, now time.Time) (application.Attempt, error) {
	tx, err := q.db.Begin(ctx)
	if err != nil {
		return nil, err
	}
	a := &attempt{tx: tx}
	if _, err := tx.Exec(ctx, "SET LOCAL app.mail_dispatch = 'on'"); err != nil {
		a.Release()
		return nil, err
	}
	err = tx.QueryRow(ctx, `SELECT id,recipient,subject,body,attempts FROM mail_outbox
   WHERE sent_at IS NULL AND failed_at IS NULL AND available_at <= $1
   ORDER BY available_at,id LIMIT 1 FOR UPDATE SKIP LOCKED`, now).Scan(&a.id, &a.message.To, &a.message.Subject, &a.message.Body, &a.attempts)
	if err != nil {
		a.Release()
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	return a, nil
}

func (a *attempt) Message() (domain.Message, int) { return a.message, a.attempts }

func (a *attempt) Release() {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = a.tx.Rollback(ctx)
}

func (a *attempt) Complete(ctx context.Context, result domain.Delivery, now time.Time) error {
	var err error
	if result.RetryAfter > 0 {
		_, err = a.tx.Exec(ctx, `UPDATE mail_outbox SET attempts=attempts+1,available_at=$2 WHERE id=$1`, a.id, now.Add(result.RetryAfter))
	} else {
		_, err = a.tx.Exec(ctx, `UPDATE mail_outbox SET attempts=attempts+1,
   sent_at=CASE WHEN $2 THEN $3::timestamptz END,
   failed_at=CASE WHEN NOT $2 THEN $3::timestamptz END,
   recipient=NULL,subject=NULL,body=NULL WHERE id=$1`, a.id, result.Sent, now)
	}
	if err != nil {
		return err
	}
	return a.tx.Commit(ctx)
}
