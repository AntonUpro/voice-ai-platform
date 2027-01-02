package postgres

import (
	"context"

	"github.com/AntonUpro/voice-ai-platform/services/platform/internal/dbscope"
	app "github.com/AntonUpro/voice-ai-platform/services/platform/internal/identity/application"
	"github.com/jackc/pgx/v5"
)

func (a *access) AuditEvents(ctx context.Context, id string, limit int, token string) ([]app.AuditEvent, error) {
	rows, err := a.tx.Query(ctx, `SELECT e.id::text,e.organization_id::text,coalesce(e.actor_id::text,''),e.action,
 e.object_type,e.object_id::text,e.occurred_at,e.success,e.object_version,e.linked_scenario_id::text
 FROM organization_events e
 LEFT JOIN organization_events cursor ON cursor.organization_id=$1 AND cursor.id=nullif($3,'')::uuid
 WHERE e.organization_id=$1 AND ($3='' OR e.occurred_at<cursor.occurred_at
 OR (e.occurred_at=cursor.occurred_at AND e.id>cursor.id))
 ORDER BY e.occurred_at DESC,e.id LIMIT $2`, id, limit, token)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[app.AuditEvent])
}

func (a *access) OwnMemberships(ctx context.Context) ([]string, error) {
	rows, err := a.tx.Query(ctx, `SELECT organization_id::text FROM memberships WHERE user_id=$1 ORDER BY organization_id`, a.user)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

func (a *access) LockOrganization(ctx context.Context, id string) error {
	if err := dbscope.SetOrganization(ctx, a.tx, id); err != nil {
		return err
	}
	_, err := a.tx.Exec(ctx, "SELECT id FROM organizations WHERE id=$1 FOR UPDATE", id)
	return err
}

func (a *access) DeleteAccount(ctx context.Context) error {
	// FK actions revoke sessions and one-time links and clear historical actor IDs.
	var id string
	return a.tx.QueryRow(ctx, "DELETE FROM users WHERE id=$1 RETURNING id::text", a.user).Scan(&id)
}
