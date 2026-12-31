package postgres

import (
	"context"
	"errors"
	"time"

	"github.com/AntonUpro/voice-ai-platform/services/platform/internal/dbscope"
	app "github.com/AntonUpro/voice-ai-platform/services/platform/internal/identity/application"
	"github.com/AntonUpro/voice-ai-platform/services/platform/internal/identity/domain"
	mail "github.com/AntonUpro/voice-ai-platform/services/platform/internal/mail/application"
	maildb "github.com/AntonUpro/voice-ai-platform/services/platform/internal/mail/repository/postgres"
	"github.com/jackc/pgx/v5"
)

func (a *access) Incoming(ctx context.Context) ([]app.Invitation, error) {
	return a.invitations(ctx, `SELECT id::text,organization_id::text,organization_name,email,role,expires_at
 FROM incoming_invitations() WHERE expires_at>$1 ORDER BY expires_at,id`, a.now)
}

func (a *access) Outgoing(ctx context.Context, id string) ([]app.Invitation, error) {
	return a.invitations(ctx, `SELECT i.id::text,i.organization_id::text,o.name,i.email,i.role,i.expires_at
 FROM invitations i JOIN organizations o ON o.id=i.organization_id
 WHERE i.organization_id=$1 AND i.closed_at IS NULL AND i.expires_at>$2 ORDER BY i.expires_at,i.id`, id, a.now)
}

func (a *access) invitations(ctx context.Context, query string, args ...any) ([]app.Invitation, error) {
	rows, err := a.tx.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[app.Invitation])
}

func (a *access) Pending(ctx context.Context, id, key string) (app.Invitation, error) {
	i := app.Invitation{ID: key, OrganizationID: id}
	err := a.tx.QueryRow(ctx, `SELECT email,role,expires_at FROM invitations
 WHERE organization_id=$1 AND id=$2 AND closed_at IS NULL AND expires_at>$3 FOR UPDATE`, id, key, a.now).Scan(&i.Email, &i.Role, &i.Expires)
	if errors.Is(err, pgx.ErrNoRows) {
		return i, app.ErrStaffNotFound
	}
	return i, err
}

func (a *access) DeliveryCount(ctx context.Context, id string, since time.Time) (int, error) {
	var count int
	err := a.tx.QueryRow(ctx, "SELECT count(*) FROM invitations WHERE organization_id=$1 AND sent_at>$2", id, since).Scan(&count)
	return count, err
}

func (a *access) IssueInvitation(ctx context.Context, i app.Invitation, digest [32]byte, enqueue func(mail.Writer) error) (string, error) {
	_, err := a.tx.Exec(ctx, `UPDATE invitations SET closed_at=$3 WHERE organization_id=$1 AND email=$2
 AND closed_at IS NULL AND expires_at<=$3`, i.OrganizationID, i.Email, a.now)
	if err != nil {
		return "", err
	}
	var key string
	err = a.tx.QueryRow(ctx, `INSERT INTO invitations(organization_id,sender_id,email,role,token_hash,sent_at,expires_at)
 SELECT $1,$2,$3,$4,$5,$6,$7 WHERE NOT EXISTS(SELECT FROM organization_members() WHERE lower(email)=$3)
 ON CONFLICT (email,organization_id) WHERE closed_at IS NULL DO NOTHING RETURNING id::text`,
		i.OrganizationID, a.user, i.Email, i.Role, digest[:], a.now, i.Expires).Scan(&key)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", app.ErrAlreadyInvited
	}
	if err != nil {
		return "", err
	}
	return key, enqueue(maildb.InTx(a.tx))
}

func (a *access) CloseInvitation(ctx context.Context, id, key string) error {
	tag, err := a.tx.Exec(ctx, `UPDATE invitations SET closed_at=$3 WHERE organization_id=$1 AND id=$2 AND closed_at IS NULL`, id, key, a.now)
	if err == nil && tag.RowsAffected() != 1 {
		return app.ErrStaffNotFound
	}
	return err
}

func (a *access) RecipientInvitation(ctx context.Context, id, key string, digest []byte) (app.Invitation, domain.Role, error) {
	i := app.Invitation{OrganizationID: id}
	if err := dbscope.SetOrganization(ctx, a.tx, id); err != nil {
		return i, "", err
	}
	// Serialize with staff edits, then read a fresh snapshot of invitation and sender.
	err := a.tx.QueryRow(ctx, "SELECT name FROM organizations WHERE id=$1 AND status='active' FOR UPDATE", id).Scan(&i.OrganizationName)
	if errors.Is(err, pgx.ErrNoRows) {
		return i, "", app.ErrStaffNotFound
	}
	if err != nil {
		return i, "", err
	}
	var sender domain.Role
	err = a.tx.QueryRow(ctx, `SELECT i.id::text,i.role,i.expires_at,m.role FROM invitations i
 JOIN memberships m ON m.organization_id=i.organization_id AND m.user_id=i.sender_id
 JOIN users u ON u.id=$2 AND lower(u.email)=i.email
 WHERE i.organization_id=$1 AND i.closed_at IS NULL
 AND (i.id=nullif($3,'')::uuid OR i.token_hash=$4) FOR UPDATE OF i`, id, a.user, key, digest).Scan(&i.ID, &i.Role, &i.Expires, &sender)
	if errors.Is(err, pgx.ErrNoRows) {
		return i, "", app.ErrStaffNotFound
	}
	return i, sender, err
}

func (a *access) Join(ctx context.Context, i app.Invitation) error {
	if err := a.CloseInvitation(ctx, i.OrganizationID, i.ID); err != nil {
		return err
	}
	tag, err := a.tx.Exec(ctx, `INSERT INTO memberships(organization_id,user_id,role) VALUES ($1,$2,$3) ON CONFLICT DO NOTHING`, i.OrganizationID, a.user, i.Role)
	if err == nil && tag.RowsAffected() != 1 {
		return app.ErrAlreadyInvited
	}
	return err
}
