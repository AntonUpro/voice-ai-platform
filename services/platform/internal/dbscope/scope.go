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
	return pgx.BeginFunc(ctx, db, func(tx pgx.Tx) error {
		if err := SetOrganization(ctx, tx, id); err != nil {
			return err
		}
		return work(tx)
	})
}

// SetOrganization binds an existing transaction to one organization.
// User operations must verify membership before returning any data.
func SetOrganization(ctx context.Context, tx pgx.Tx, id string) error {
	if !organization.ValidID(id) {
		return errors.New("invalid organization ID")
	}
	_, err := tx.Exec(ctx, "SELECT set_config('app.organization_id', $1, true)", id)
	return err
}
