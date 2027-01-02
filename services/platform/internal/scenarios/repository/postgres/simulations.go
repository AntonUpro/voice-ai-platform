package postgres

import (
	"context"
	"errors"

	"github.com/AntonUpro/voice-ai-platform/internal/dialogue"
	app "github.com/AntonUpro/voice-ai-platform/services/platform/internal/scenarios/application"
	"github.com/jackc/pgx/v5"
)

func (d drafts) CreateSimulation(ctx context.Context, s app.SimulationSnapshot, p dialogue.Position) (string, error) {
	var id string
	err := d.tx.QueryRow(ctx, `INSERT INTO simulations(organization_id,user_id,snapshot,position)
 VALUES ($1,$2,$3,$4) RETURNING id::text`, d.org, d.user, s, p).Scan(&id)
	return id, err
}

// Another member's test is reported as missing, like another organization's.
func (d drafts) LockSimulation(ctx context.Context, id string) (app.Simulation, error) {
	var s app.Simulation
	err := d.tx.QueryRow(ctx, `SELECT snapshot,position FROM simulations
 WHERE organization_id=$1 AND id=$2 AND user_id=$3 FOR UPDATE`, d.org, id, d.user).Scan(&s.Snapshot, &s.Progress)
	if errors.Is(err, pgx.ErrNoRows) {
		return s, app.ErrNotFound
	}
	return s, err
}

func (d drafts) SaveSimulation(ctx context.Context, id string, p app.Progress) error {
	_, err := d.tx.Exec(ctx, `UPDATE simulations SET position=$4,updated_at=now()
 WHERE organization_id=$1 AND id=$2 AND user_id=$3`, d.org, id, d.user, p)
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
