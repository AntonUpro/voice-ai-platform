package postgres

import (
	"context"
	"errors"
	"time"

	"github.com/AntonUpro/voice-ai-platform/services/platform/internal/dbscope"
	app "github.com/AntonUpro/voice-ai-platform/services/platform/internal/scenarios/application"
	"github.com/jackc/pgx/v5"
)

func (d drafts) CreateSimulation(ctx context.Context, s app.Simulation, limit int) (string, error) {
	var id string
	// Start holds the organization lock. A separate statement sees prior starts.
	err := d.tx.QueryRow(ctx, `INSERT INTO simulations(organization_id,user_id,snapshot,position,updated_at)
 SELECT $1,$2,$3,$4,$5 WHERE (SELECT count(*) FROM simulations
 WHERE organization_id=$1 AND updated_at>$6 AND NOT coalesce((position->>'Finished')::boolean,false)) < $7
 RETURNING id::text`, d.org, d.user, s.Snapshot, s.Progress, s.UpdatedAt, s.UpdatedAt.Add(-app.SimulationIdleTimeout), limit).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", app.Incompatibility("Достигнут лимит одновременных проверок. Завершите одну из них.")
	}
	return id, err
}

// Another member's test is reported as missing, like another organization's.
func (d drafts) LockSimulation(ctx context.Context, id string) (app.Simulation, error) {
	var s app.Simulation
	err := d.tx.QueryRow(ctx, `SELECT snapshot,position,updated_at FROM simulations
 WHERE organization_id=$1 AND id=$2 AND user_id=$3 FOR UPDATE`, d.org, id, d.user).Scan(&s.Snapshot, &s.Progress, &s.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return s, app.ErrNotFound
	}
	return s, err
}

func (d drafts) SaveSimulation(ctx context.Context, id string, p app.Progress, now time.Time) error {
	_, err := d.tx.Exec(ctx, `UPDATE simulations SET position=$4,updated_at=$5
 WHERE organization_id=$1 AND id=$2 AND user_id=$3`, d.org, id, d.user, p, now)
	return err
}

func (d drafts) DeleteSimulation(ctx context.Context, id string) error {
	tag, err := d.tx.Exec(ctx, `DELETE FROM simulations WHERE organization_id=$1 AND id=$2 AND user_id=$3`, d.org, id, d.user)
	if err == nil && tag.RowsAffected() == 0 {
		return app.ErrNotFound
	}
	return err
}

func (d drafts) RecordClassification(ctx context.Context, model string, tokens int) error {
	_, err := d.tx.Exec(ctx, `INSERT INTO testing_model_usage(organization_id,purpose,model,unit,quantity)
 VALUES ($1,'text_simulation',$2,'token',$3)`, d.org, model, tokens)
	return err
}

// DeleteExpired discovers only the next organization. Deletion runs as voice_app
// and rechecks the cutoff under that organization's transaction-local RLS.
func (r Repository) DeleteExpired(ctx context.Context, cutoff time.Time) (bool, error) {
	found := false
	err := pgx.BeginFunc(ctx, r.Sessions.DB, func(tx pgx.Tx) error {
		var org string
		err := tx.QueryRow(ctx, `SELECT organization_id::text FROM next_expired_simulation($1)`, cutoff).Scan(&org)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		if err := dbscope.SetOrganization(ctx, tx, org); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `DELETE FROM simulations WHERE organization_id=$1 AND id IN
 (SELECT id FROM simulations WHERE organization_id=$1 AND updated_at<=$2 ORDER BY updated_at,id LIMIT 100 FOR UPDATE SKIP LOCKED)`, org, cutoff)
		found = true
		return err
	})
	return found, err
}
