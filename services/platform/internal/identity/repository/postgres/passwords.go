package postgres

import (
	"context"
	"crypto/sha256"
	"time"

	app "github.com/AntonUpro/voice-ai-platform/services/platform/internal/identity/application"
	mail "github.com/AntonUpro/voice-ai-platform/services/platform/internal/mail/application"
	maildb "github.com/AntonUpro/voice-ai-platform/services/platform/internal/mail/repository/postgres"
	"github.com/jackc/pgx/v5"
)

func (r Sessions) IssueReset(ctx context.Context, v app.Verification, now time.Time, limit int, enqueue func(mail.Writer) error) error {
	key := sha256.Sum256([]byte(v.Email))
	return pgx.BeginFunc(ctx, r.DB, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `
 INSERT INTO password_reset_limits(address_hash,attempts) VALUES ($1,ARRAY[$2::timestamptz])
 ON CONFLICT(address_hash) DO UPDATE SET attempts=
 array_append(ARRAY(SELECT t FROM unnest(password_reset_limits.attempts) t WHERE t>$3),$2)
 WHERE (SELECT count(*) FROM unnest(password_reset_limits.attempts) t WHERE t>$3)<$4`, key[:], now, now.Add(-time.Hour), limit)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return app.ErrRateLimited
		}
		var id *string
		if err := tx.QueryRow(ctx, "SELECT issue_password_reset($1,$2,$3,$4)::text", v.Email, v.Digest[:], now, v.Expires).Scan(&id); err != nil {
			return err
		}
		if id == nil {
			return enqueue(maildb.ReserveOnly(tx))
		}
		return enqueue(maildb.InTx(tx))
	})
}

func (r Sessions) ConsumeReset(ctx context.Context, digest [32]byte, clock func() time.Time, hash func() string) error {
	return pgx.BeginFunc(ctx, r.DB, func(tx pgx.Tx) error {
		var id *string
		if err := tx.QueryRow(ctx, "SELECT lock_password_reset($1)::text", digest[:]).Scan(&id); err != nil {
			return err
		}
		if id == nil {
			return app.ErrResetLink
		}
		replacement := hash()
		now := clock()
		// Check the deadline and consume in a fresh statement after waiting for the lock.
		if err := tx.QueryRow(ctx, "SELECT reset_password($1,$2,$3)::text", digest[:], now, replacement).Scan(&id); err != nil {
			return err
		}
		if id == nil {
			return app.ErrResetLink
		}
		a := access{tx: tx, user: *id, now: now}
		if err := a.scope(ctx); err != nil {
			return err
		}
		return a.event(ctx, "reset_password", "", true)
	})
}

func (a *access) PasswordHash(ctx context.Context) (string, error) {
	var previous string
	err := a.tx.QueryRow(ctx, `SELECT digest FROM users u CROSS JOIN LATERAL lock_login(u.email) l
 WHERE u.id=$1 AND l.account=u.id`, a.user).Scan(&previous)
	return previous, err
}

func (a *access) ChangePassword(ctx context.Context, replace func(string) (string, error)) error {
	previous, err := a.PasswordHash(ctx)
	if err != nil {
		return err
	}
	next, err := replace(previous)
	if err != nil {
		return err
	}
	var changed bool
	if err := a.tx.QueryRow(ctx, "SELECT change_password($1,$2,$3) IS NOT NULL", previous, next, a.now).Scan(&changed); err != nil {
		return err
	}
	if !changed {
		return app.ErrCurrentPassword
	}
	return a.event(ctx, "change_password", a.current, true)
}
