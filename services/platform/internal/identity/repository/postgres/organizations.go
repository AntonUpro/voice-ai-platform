package postgres

import (
	"context"
	"errors"

	"github.com/AntonUpro/voice-ai-platform/services/platform/internal/dbscope"
	app "github.com/AntonUpro/voice-ai-platform/services/platform/internal/identity/application"
	"github.com/jackc/pgx/v5"
)

func (a *access) CreateOrganization(ctx context.Context, name, zone string) (app.Organization, error) {
	var o app.Organization
	if err := a.tx.QueryRow(ctx, "SELECT gen_random_uuid()::text").Scan(&o.ID); err != nil {
		return o, err
	}
	if err := dbscope.SetOrganization(ctx, a.tx, o.ID); err != nil {
		return o, err
	}
	err := a.tx.QueryRow(ctx, `INSERT INTO organizations(id,name,timezone,created_at,updated_at)
 VALUES ($1,$2,$3,$4,$4) RETURNING name,timezone,status`, o.ID, name, zone, a.now).Scan(&o.Name, &o.Timezone, &o.Status)
	if err != nil {
		return o, err
	}
	err = a.tx.QueryRow(ctx, `INSERT INTO memberships(organization_id,user_id,role)
 VALUES ($1,$2,'owner') RETURNING role`, o.ID, a.user).Scan(&o.Role)
	if err != nil {
		return o, err
	}
	_, err = a.tx.Exec(ctx, `INSERT INTO organization_events(organization_id,actor_id,action,object_type,object_id,occurred_at,success)
 VALUES ($1,$2,'create_organization','organization',$1,$3,true),
 ($1,$2,'grant_owner','membership',$2,$3,true)`, o.ID, a.user, a.now)
	return o, err
}

func (a *access) ListOrganizations(ctx context.Context) ([]app.Organization, error) {
	rows, err := a.tx.Query(ctx, "SELECT id::text,name,timezone,role,status FROM my_organizations($1) ORDER BY id", a.now.Add(-app.DeletionPeriod))
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[app.Organization])
}

func (a *access) Organization(ctx context.Context, id string, forUpdate bool) (app.Organization, error) {
	var o app.Organization
	if err := dbscope.SetOrganization(ctx, a.tx, id); err != nil {
		return o, err
	}
	query := `SELECT o.id::text,o.name,o.timezone,m.role,o.status
 FROM organizations o JOIN memberships m ON m.organization_id=o.id
 WHERE o.id=$1 AND m.user_id=$2 AND o.status='active'`
	if forUpdate {
		query += " FOR UPDATE OF o FOR SHARE OF m"
	}
	err := a.tx.QueryRow(ctx, query, id, a.user).Scan(&o.ID, &o.Name, &o.Timezone, &o.Role, &o.Status)
	if errors.Is(err, pgx.ErrNoRows) {
		return o, app.ErrOrganizationNotFound
	}
	return o, err
}

func (a *access) SaveSettings(ctx context.Context, o app.Organization) error {
	_, err := a.tx.Exec(ctx, `UPDATE organizations SET name=$2,timezone=$3,updated_at=greatest(updated_at,$4) WHERE id=$1`, o.ID, o.Name, o.Timezone, a.now)
	return err
}

func (a *access) RecordSettingsChange(ctx context.Context, id string, success bool) error {
	_, err := a.tx.Exec(ctx, `INSERT INTO organization_events(organization_id,actor_id,action,object_type,object_id,occurred_at,success)
 VALUES ($1,$2,'update_organization','organization',$1,$3,$4)`, id, a.user, a.now, success)
	return err
}
