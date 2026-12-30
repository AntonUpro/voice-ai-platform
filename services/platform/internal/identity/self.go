// Package identity implements account and membership operations in Platform.
package identity

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Membership struct{ OrganizationID, Role string }
type Profile struct {
	Name, Email string
	Memberships []Membership
}

// Self takes a verified user ID from Platform, never an ID supplied by a client.
func Self(ctx context.Context, db *pgxpool.Pool, userID string) (Profile, error) {
	var p Profile
	err := pgx.BeginTxFunc(ctx, db, pgx.TxOptions{AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SELECT set_config('app.user_id', $1, true)`, userID); err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, `SELECT name,email FROM users WHERE id=$1`, userID).Scan(&p.Name, &p.Email); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, `SELECT organization_id::text,role FROM memberships WHERE user_id=$1 ORDER BY organization_id`, userID)
		if err != nil {
			return err
		}
		p.Memberships, err = pgx.CollectRows(rows, pgx.RowToStructByPos[Membership])
		return err
	})
	if err != nil {
		return Profile{}, err
	}
	return p, nil
}
