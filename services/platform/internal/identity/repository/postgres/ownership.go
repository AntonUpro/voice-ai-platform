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

func (a *access) TransferRecipient(ctx context.Context, id, user string) (app.Member, error) {
	m := app.Member{UserID: user}
	err := a.tx.QueryRow(ctx, `SELECT email,role FROM organization_members()
 WHERE current_setting('app.organization_id')=$1 AND user_id=$2`, id, user).Scan(&m.Email, &m.Role)
	if errors.Is(err, pgx.ErrNoRows) {
		return m, app.ErrStaffNotFound
	}
	return m, err
}

func (a *access) CurrentTransfer(ctx context.Context, id string) (app.Transfer, error) {
	var t app.Transfer
	err := a.tx.QueryRow(ctx, `SELECT t.id::text,t.sender_id::text,t.recipient_id::text,t.expires_at
 FROM ownership_transfers t JOIN memberships m ON m.organization_id=t.organization_id AND m.user_id=t.sender_id
 WHERE t.organization_id=$1 AND t.closed_at IS NULL AND m.role='owner'`, id).Scan(&t.ID, &t.SenderID, &t.RecipientID, &t.Expires)
	if errors.Is(err, pgx.ErrNoRows) {
		return t, nil
	}
	return t, err
}

func (a *access) invalidateTransfer(ctx context.Context, id, recipient string) error {
	_, err := a.tx.Exec(ctx, `WITH closed AS (
 UPDATE ownership_transfers SET closed_at=$3 WHERE organization_id=$1 AND closed_at IS NULL
 AND ($2::text='' OR recipient_id=nullif($2,'')::uuid) RETURNING id,expires_at)
 INSERT INTO organization_events(organization_id,actor_id,action,object_type,object_id,occurred_at,success)
 SELECT $1,$4,'invalidate_transfer','ownership_transfer',id,$3,true FROM closed WHERE expires_at>$3`, id, recipient, a.now, a.user)
	return err
}

func (a *access) ReplaceTransfer(ctx context.Context, id string, t app.Transfer, enqueue func(mail.Writer, string) error) (string, error) {
	if err := a.invalidateTransfer(ctx, id, ""); err != nil {
		return "", err
	}
	var key string
	err := a.tx.QueryRow(ctx, `INSERT INTO ownership_transfers(organization_id,sender_id,recipient_id,expires_at)
 VALUES($1,$2,$3,$4) RETURNING id::text`, id, a.user, t.RecipientID, t.Expires).Scan(&key)
	if err != nil {
		return "", err
	}
	return key, enqueue(maildb.InTx(a.tx), key)
}

func (a *access) CloseTransfer(ctx context.Context, id, key string) error {
	tag, err := a.tx.Exec(ctx, "UPDATE ownership_transfers SET closed_at=$3 WHERE organization_id=$1 AND id=$2 AND closed_at IS NULL", id, key, a.now)
	if err == nil && tag.RowsAffected() != 1 {
		return app.ErrTransferNotFound
	}
	return err
}

func (a *access) RequestDeletion(ctx context.Context, id string, now time.Time) error {
	a.now = now
	if err := a.invalidateTransfer(ctx, id, ""); err != nil {
		return err
	}
	_, err := a.tx.Exec(ctx, `WITH closed AS (
 UPDATE invitations SET closed_at=$2 WHERE organization_id=$1 AND closed_at IS NULL RETURNING id,expires_at)
 INSERT INTO organization_events(organization_id,actor_id,action,object_type,object_id,occurred_at,success)
 SELECT $1,$3,'invalidate_invitation','invitation',id,$2,true FROM closed WHERE expires_at>$2`, id, now, a.user)
	if err != nil {
		return err
	}
	_, err = a.tx.Exec(ctx, "UPDATE organizations SET status='pending_deletion',deletion_requested_at=$2,updated_at=$2 WHERE id=$1", id, now)
	return err
}

func (a *access) PendingDeletion(ctx context.Context, id string) (domain.Role, time.Time, error) {
	var role domain.Role
	var requested time.Time
	if err := dbscope.SetOrganization(ctx, a.tx, id); err != nil {
		return role, requested, err
	}
	err := a.tx.QueryRow(ctx, `SELECT m.role,o.deletion_requested_at FROM organizations o JOIN memberships m ON m.organization_id=o.id
 WHERE o.id=$1 AND m.user_id=$2 AND o.status='pending_deletion' FOR UPDATE OF o FOR SHARE OF m`, id, a.user).Scan(&role, &requested)
	if errors.Is(err, pgx.ErrNoRows) {
		return role, requested, app.ErrOrganizationNotFound
	}
	return role, requested, err
}

func (a *access) Restore(ctx context.Context, id string, now time.Time) error {
	_, err := a.tx.Exec(ctx, "UPDATE organizations SET status='active',deletion_requested_at=NULL,updated_at=$2 WHERE id=$1", id, now)
	return err
}

func (r Sessions) QueueDeletion(ctx context.Context, cutoff, now time.Time) (bool, error) {
	var id *string
	err := pgx.BeginFunc(ctx, r.DB, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, "SELECT next_deletion($1)::text", cutoff).Scan(&id); err != nil || id == nil {
			return err
		}
		if err := dbscope.SetOrganization(ctx, tx, *id); err != nil {
			return err
		}
		tag, err := tx.Exec(ctx, `WITH queued AS (
 UPDATE organizations SET status='cleanup_queued',updated_at=$2
 WHERE id=$1 AND status='pending_deletion' AND deletion_requested_at<=$3 RETURNING id),
 released AS (
 DELETE FROM memberships WHERE organization_id IN (SELECT id FROM queued) AND role='owner' RETURNING organization_id),
 jobs AS (
 INSERT INTO organization_cleanup_jobs(organization_id,queued_at) SELECT organization_id,$2 FROM released)
 INSERT INTO organization_events(organization_id,action,object_type,object_id,occurred_at,success)
 SELECT organization_id,'queue_cleanup','organization',organization_id,$2,true FROM released`, *id, now, cutoff)
		if err == nil && tag.RowsAffected() != 1 {
			return errors.New("cleanup requires exactly one owner")
		}
		return err
	})
	return id != nil && err == nil, err
}
