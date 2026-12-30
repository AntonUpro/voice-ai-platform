package voice

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"

	"github.com/AntonUpro/voice-ai-platform/services/platform/internal/dbscope"
	identity "github.com/AntonUpro/voice-ai-platform/services/platform/internal/identity/application"
	identitypg "github.com/AntonUpro/voice-ai-platform/services/platform/internal/identity/repository/postgres"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

func applicationPool(t *testing.T, admin *pgxpool.Pool) *pgxpool.Pool {
	ctx := t.Context()
	if _, err := admin.Exec(ctx, readSQL(t, "../../../../migrations/005_isolation.sql")); err != nil {
		t.Fatal(err)
	}
	if err := dbscope.Check(ctx, admin); err == nil {
		t.Fatal("accepted migration connection")
	}
	cfg := admin.Config()
	if cfg.MaxConns < 2 {
		cfg.MaxConns = 2 // Concurrent Open requests must be able to contend in PostgreSQL.
	}
	cfg.AfterConnect = func(ctx context.Context, c *pgx.Conn) error {
		_, err := c.Exec(ctx, "SET ROLE voice_app")
		return err
	}
	app, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	if err := dbscope.Check(ctx, app); err != nil {
		app.Close()
		t.Fatal(err)
	}
	return app
}

func testIsolation(t *testing.T, admin, rpcPool *pgxpool.Pool) {
	ctx := t.Context()
	cfg := rpcPool.Config()
	cfg.MinConns, cfg.MinIdleConns, cfg.MaxConns = 0, 0, 1
	app, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer app.Close()
	var pid int
	if err := app.QueryRow(ctx, "SELECT pg_backend_pid()").Scan(&pid); err != nil {
		t.Fatal(err)
	}
	closed := func() {
		t.Helper()
		var ok bool
		err := app.QueryRow(ctx, `SELECT pg_backend_pid()=$1
   AND NOT EXISTS (SELECT FROM users) AND NOT EXISTS (SELECT FROM memberships)
   AND NOT EXISTS (SELECT FROM organizations) AND NOT EXISTS (SELECT FROM voice_calls)
   AND NOT EXISTS (SELECT FROM voice_turns) AND NOT EXISTS (SELECT FROM voice_scenario_versions)`, pid).Scan(&ok)
		if err != nil || !ok {
			t.Fatal("unscoped access or connection changed", err)
		}
	}
	denied := func(err error) {
		t.Helper()
		var e *pgconn.PgError
		if !errors.As(err, &e) || e.Code != "42501" {
			t.Fatalf("expected permission denied, got %v", err)
		}
	}
	closed()
	_, err = app.Exec(ctx, "SELECT password_hash FROM users")
	denied(err)
	const insert = `INSERT INTO voice_turns VALUES ($1,$2,99,'caller','test')`
	_, err = app.Exec(ctx, insert, shopID, "session-shop")
	denied(err)
	rollback := errors.New("rollback")
	for _, end := range []error{nil, rollback} {
		for _, org := range []struct{ id, name string }{{shopID, "shop"}, {otherID, "other"}} {
			// A background job has no incoming RPC metadata or user context.
			err := dbscope.Organization(context.Background(), app, org.id, func(tx pgx.Tx) error {
				var ok bool
				err := tx.QueryRow(ctx, `SELECT pg_backend_pid()=$1 AND NOT EXISTS (SELECT FROM users)
     AND (SELECT count(*)=1 AND min(name)=$2 FROM organizations)
     AND (SELECT count(*)=1 AND bool_and(organization_id=$3) FROM memberships)
     AND (SELECT bool_and(organization_id=$3) FROM voice_calls)
     AND (SELECT bool_and(organization_id=$3) FROM voice_scenario_versions)
     AND (SELECT bool_and(organization_id=$3) FROM voice_turns)`, pid, org.name, org.id).Scan(&ok)
				if err != nil {
					return err
				}
				if !ok {
					return errors.New("unexpected organization visibility")
				}
				for _, op := range []struct {
					query string
					want  int64
					args  []any
				}{
					{insert, 1, []any{org.id, "session-" + org.name}},
					{`UPDATE voice_turns SET body='edited' WHERE sequence=99`, 1, nil},
					{`DELETE FROM voice_turns WHERE sequence=99`, 1, nil},
					{`UPDATE voice_turns SET body='foreign' WHERE organization_id<>$1`, 0, []any{org.id}},
					{`DELETE FROM voice_turns WHERE organization_id<>$1`, 0, []any{org.id}},
				} {
					tag, err := tx.Exec(ctx, op.query, op.args...)
					if err != nil {
						return err
					}
					if tag.RowsAffected() != op.want {
						return fmt.Errorf("%s affected %d rows, want %d", op.query, tag.RowsAffected(), op.want)
					}
				}
				return end
			})
			if err != end {
				t.Fatal(err)
			}
			closed()
		}
	}
	for _, q := range []string{insert, `UPDATE voice_turns SET organization_id=$1,session_id=$2 WHERE sequence=1`} {
		denied(dbscope.Organization(ctx, app, shopID, func(tx pgx.Tx) error {
			_, err := tx.Exec(ctx, q, otherID, "legacy")
			return err
		}))
		closed()
	}
	var uid string
	if err := admin.QueryRow(ctx, `SELECT id::text FROM users WHERE name='Shop'`).Scan(&uid); err != nil {
		t.Fatal(err)
	}
	if _, err := admin.Exec(ctx, `INSERT INTO memberships (organization_id,user_id,role) VALUES ($1,$2,'viewer')`, otherID, uid); err != nil {
		t.Fatal(err)
	}
	err = pgx.BeginFunc(ctx, app, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SELECT set_config('app.user_id',$1,true)`, uid); err != nil {
			return err
		}
		var ok bool
		if err := tx.QueryRow(ctx, `SELECT (SELECT count(*)=1 AND bool_and(id=$1) FROM users)
    AND (SELECT count(*)=2 AND bool_and(user_id=$1) FROM memberships)
    AND NOT EXISTS (SELECT FROM organizations) AND NOT EXISTS (SELECT FROM voice_calls)`, uid).Scan(&ok); err != nil {
			return err
		}
		if !ok {
			return errors.New("unexpected user visibility")
		}
		tag, err := tx.Exec(ctx, "DELETE FROM memberships")
		if err != nil {
			return err
		}
		if tag.RowsAffected() != 0 {
			return errors.New("user context permitted membership deletion")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	closed()
	profile, err := identity.Self(ctx, identitypg.NewProfileRepository(app), uid)
	if err != nil || profile.Email != "shop@example.invalid" || !slices.Equal(profile.Memberships, []identity.Membership{
		{OrganizationID: shopID, Role: "owner"},
		{OrganizationID: otherID, Role: "viewer"},
	}) {
		t.Fatal(profile, err)
	}
	closed()
}

func testProfileWithoutMembership(t *testing.T, admin, app *pgxpool.Pool) {
	ctx := t.Context()
	var id string
	if err := admin.QueryRow(ctx, `INSERT INTO users (name,email)
 VALUES ('Solo','solo@example.invalid') RETURNING id::text`).Scan(&id); err != nil {
		t.Fatal(err)
	}
	profiles := identitypg.NewProfileRepository(app)
	p, err := identity.Self(ctx, profiles, id)
	if err != nil || p.Name != "Solo" || p.Email != "solo@example.invalid" || len(p.Memberships) != 0 {
		t.Fatal(p, err)
	}
	if _, err := identity.Self(ctx, profiles, "00000000-0000-4000-8000-000000000000"); !errors.Is(err, identity.ErrProfileNotFound) {
		t.Fatalf("expected missing profile, got %v", err)
	}
}
