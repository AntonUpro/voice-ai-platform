package postgres

import (
	"context"
	"crypto/sha256"
	"errors"
	"net/netip"
	"time"

	"github.com/AntonUpro/voice-ai-platform/services/platform/internal/identity/application"
	mail "github.com/AntonUpro/voice-ai-platform/services/platform/internal/mail/application"
	maildb "github.com/AntonUpro/voice-ai-platform/services/platform/internal/mail/repository/postgres"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Registrations struct{ DB *pgxpool.Pool }

func (r Registrations) Check(ctx context.Context) error {
	var ready bool
	err := r.DB.QueryRow(ctx, `SELECT to_regclass('registration_limits') IS NOT NULL
  AND to_regclass('registration_events') IS NOT NULL
  AND to_regclass('email_verifications') IS NOT NULL`).Scan(&ready)
	if err != nil || !ready {
		return errors.New("registration unavailable, check migration 007")
	}
	return nil
}

// The upsert serializes attempts from the same address. Keep only the rolling hour.
func (r Registrations) Reserve(ctx context.Context, ip netip.Addr, now time.Time, limit int) error {
	key := sha256.Sum256(ip.AsSlice())
	tag, err := r.DB.Exec(ctx, `
 INSERT INTO registration_limits (ip_hash,attempts) VALUES ($1,ARRAY[$2::timestamptz])
 ON CONFLICT (ip_hash) DO UPDATE SET attempts =
   array_append(ARRAY(SELECT t FROM unnest(registration_limits.attempts) t WHERE t > $3), $2)
 WHERE (SELECT count(*) FROM unnest(registration_limits.attempts) t WHERE t > $3) < $4`, key[:], now, now.Add(-time.Hour), limit)
	if err == nil && tag.RowsAffected() == 0 {
		return application.ErrRateLimited
	}
	return err
}

func (r Registrations) Issue(ctx context.Context, account *application.Account, v application.Verification, enqueue func(mail.Writer) error) error {
	return pgx.BeginFunc(ctx, r.DB, func(tx pgx.Tx) error {
		var name, hash *string
		action := "resend_verification"
		if account != nil {
			name, hash = &account.Name, &account.PasswordHash
			action = "register"
		}
		var id *string
		err := tx.QueryRow(ctx, `SELECT issue_verification($1,$2,$3,$4,$5)::text`, v.Email, name, hash, v.Digest[:], v.Expires).Scan(&id)
		if err != nil || id == nil {
			return err
		}
		if err := enqueue(maildb.InTx(tx)); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `INSERT INTO registration_events(user_id,action) VALUES ($1,$2)`, *id, action)
		return err
	})
}

func (r Registrations) Verify(ctx context.Context, digest [32]byte, now time.Time) error {
	tag, err := r.DB.Exec(ctx, `INSERT INTO registration_events(user_id,action)
 SELECT id,'verify_email' FROM verify_email($1,$2) AS id WHERE id IS NOT NULL`, digest[:], now)
	if err == nil && tag.RowsAffected() == 0 {
		return application.ErrVerification
	}
	return err
}
