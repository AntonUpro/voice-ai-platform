// Package dbscope binds database access to a single Platform transaction.
package dbscope

import (
	"context"
	"errors"

	"github.com/AntonUpro/voice-ai-platform/internal/organization"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Check rejects a migration connection or a database missing the RLS migration.
func Check(ctx context.Context, db *pgxpool.Pool) error {
	var ok bool
	err := db.QueryRow(ctx, `SELECT current_user = 'voice_app' AND bool_and(row_security_active(tbl))
 FROM unnest(ARRAY['organizations','memberships','users','voice_calls','voice_turns','voice_scenario_versions']) tbl`).Scan(&ok)
	if err != nil {
		return err
	}
	if !ok {
		return errors.New("Platform requires voice_app with active row security")
	}
	return nil
}

// Organization requires an authorized organization ID, including for background jobs.
func Organization(ctx context.Context, db *pgxpool.Pool, id string, work func(pgx.Tx) error) error {
	if !organization.ValidID(id) {
		return errors.New("invalid organization ID")
	}
	return pgx.BeginFunc(ctx, db, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SELECT set_config('app.organization_id', $1, true)`, id); err != nil {
			return err
		}
		return work(tx)
	})
}
