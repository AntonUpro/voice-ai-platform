// Package postgres stores Identity data in PostgreSQL.
package postgres

import (
	"context"
	"errors"

	"github.com/AntonUpro/voice-ai-platform/services/platform/internal/identity/application"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type ProfileRepository struct {
	db *pgxpool.Pool
}

func NewProfileRepository(db *pgxpool.Pool) *ProfileRepository {
	return &ProfileRepository{db: db}
}

func (r *ProfileRepository) ByUserID(ctx context.Context, userID string) (application.Profile, error) {
	var p application.Profile
	err := pgx.BeginTxFunc(ctx, r.db, pgx.TxOptions{AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SELECT set_config('app.user_id', $1, true)`, userID); err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, `SELECT name,email FROM users WHERE id=$1`, userID).Scan(&p.Name, &p.Email); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return application.ErrProfileNotFound
			}
			return err
		}
		rows, err := tx.Query(ctx, `SELECT organization_id::text,role FROM memberships WHERE user_id=$1 ORDER BY organization_id`, userID)
		if err != nil {
			return err
		}
		p.Memberships, err = pgx.CollectRows(rows, pgx.RowToStructByPos[application.Membership])
		return err
	})
	if err != nil {
		return application.Profile{}, err
	}
	return p, nil
}
