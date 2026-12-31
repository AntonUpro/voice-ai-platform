package postgres

import (
	"context"
	"errors"

	app "github.com/AntonUpro/voice-ai-platform/services/platform/internal/identity/application"
	"github.com/AntonUpro/voice-ai-platform/services/platform/internal/identity/domain"
	"github.com/jackc/pgx/v5"
)

func (a *access) UserID() string { return a.user }

func (a *access) Members(ctx context.Context, id string) ([]app.Member, error) {
	rows, err := a.tx.Query(ctx, `SELECT user_id::text,name,email,role FROM organization_members()
 WHERE current_setting('app.organization_id')=$1 ORDER BY name,user_id`, id)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[app.Member])
}

func (a *access) MemberRole(ctx context.Context, id, user string) (domain.Role, error) {
	var role domain.Role
	err := a.tx.QueryRow(ctx, "SELECT role FROM memberships WHERE organization_id=$1 AND user_id=$2 FOR UPDATE", id, user).Scan(&role)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", app.ErrStaffNotFound
	}
	return role, err
}

func (a *access) SetMemberRole(ctx context.Context, id, user string, role domain.Role) error {
	var err error
	if role == "" {
		_, err = a.tx.Exec(ctx, "DELETE FROM memberships WHERE organization_id=$1 AND user_id=$2", id, user)
	} else {
		_, err = a.tx.Exec(ctx, "UPDATE memberships SET role=$3 WHERE organization_id=$1 AND user_id=$2", id, user, role)
	}
	if err != nil {
		return err
	}
	// Promotion to owner follows acceptance, which already closed the
	// transfer. The new owner retains all invitation privileges.
	if role == domain.Owner {
		return nil
	}
	if role != domain.Admin {
		if err := a.invalidateTransfer(ctx, id, user); err != nil {
			return err
		}
	}
	_, err = a.tx.Exec(ctx, `WITH invalidated AS (
 UPDATE invitations SET closed_at=$3 WHERE organization_id=$1 AND sender_id=$2
 AND closed_at IS NULL AND expires_at>$3 AND role<>ALL($4::text[]) RETURNING id)
 INSERT INTO organization_events(organization_id,actor_id,action,object_type,object_id,occurred_at,success)
 SELECT $1,$5,'invalidate_invitation','invitation',id,$3,true FROM invalidated`, id, user, a.now, role.AssignableRoles(), a.user)
	return err
}

func (a *access) RecordAccess(ctx context.Context, id, action, kind, object string, success bool) error {
	_, err := a.tx.Exec(ctx, `INSERT INTO organization_events(organization_id,actor_id,action,object_type,object_id,occurred_at,success)
 VALUES ($1,$2,$3,$4,$5,$6,$7)`, id, a.user, action, kind, object, a.now, success)
	return err
}
