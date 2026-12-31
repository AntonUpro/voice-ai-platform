package postgres

import (
	"context"
	"errors"
	"time"

	"github.com/AntonUpro/voice-ai-platform/internal/organization"
	app "github.com/AntonUpro/voice-ai-platform/services/platform/internal/identity/application"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Sessions struct{ DB *pgxpool.Pool }

func (r Sessions) Check(ctx context.Context) error {
	var ok bool
	err := r.DB.QueryRow(ctx, `SELECT row_security_active('user_sessions') AND row_security_active('session_events')
 AND row_security_active('ownership_transfers') AND row_security_active('organization_cleanup_jobs')
 AND row_security_active('invitations') AND row_security_active('organization_events') AND to_regclass('password_resets') IS NOT NULL
 AND has_table_privilege('organization_events','SELECT') AND has_table_privilege('users','DELETE')
 AND to_regprocedure('my_organizations(timestamptz)') IS NOT NULL
 AND to_regclass('password_reset_limits') IS NOT NULL`).Scan(&ok)
	if err != nil || !ok {
		return errors.New("sessions require migrations 008–014 and active row security")
	}
	return nil
}

type access struct {
	tx            pgx.Tx
	user, current string
	now           time.Time
}

func (a *access) scope(ctx context.Context) error {
	_, err := a.tx.Exec(ctx, "SELECT set_config('app.user_id',$1,true)", a.user)
	return err
}

func (a *access) event(ctx context.Context, action, id string, success bool) error {
	_, err := a.tx.Exec(ctx, `INSERT INTO session_events(user_id,session_id,occurred_at,action,success)
 VALUES ($1,nullif($2,'')::uuid,$3,$4,$5)`, a.user, id, a.now, action, success)
	return err
}

func (r Sessions) Login(ctx context.Context, l app.Login, clock func() time.Time, matches func(string) bool) error {
	var accepted bool
	err := pgx.BeginFunc(ctx, r.DB, func(tx pgx.Tx) error {
		a := access{tx: tx}
		var hash string
		var verified bool
		err := tx.QueryRow(ctx, "SELECT account::text,digest,verified FROM lock_login($1)", l.Email).Scan(&a.user, &hash, &verified)
		if errors.Is(err, pgx.ErrNoRows) {
			matches("")
			return app.ErrUnauthorized
		}
		if err != nil {
			return err
		}
		if err = a.scope(ctx); err != nil {
			return err
		}
		var failures int
		err = tx.QueryRow(ctx, `SELECT count(*) FROM session_events WHERE user_id=$1 AND action='login' AND NOT success AND occurred_at>$2`, a.user, clock().Add(-l.Window)).Scan(&failures)
		if err != nil {
			return err
		}
		if failures >= l.Limit {
			return app.ErrRateLimited
		}
		accepted = matches(hash) && verified
		a.now = clock()
		if accepted {
			err = tx.QueryRow(ctx, `INSERT INTO user_sessions(user_id,token_hash,device,browser,created_at,last_active_at)
 VALUES ($1,$2,$3,$4,$5,$5) RETURNING id::text`, a.user, l.Digest[:], l.Device, l.Browser, a.now).Scan(&a.current)
			if err != nil {
				return err
			}
		}
		return a.event(ctx, "login", a.current, accepted)
	})
	// A failed login must commit its event before returning 401.
	if err == nil && !accepted {
		return app.ErrUnauthorized
	}
	return err
}

func (r Sessions) WithSession(ctx context.Context, digest [32]byte, clock func() time.Time, fn func(app.SessionAccess) error) error {
	return r.withSession(ctx, digest, clock, func(a *access) error { return fn(a) })
}

// WithOrganization keeps session validation, membership and the caller's SQL in one transaction.
func (r Sessions) WithOrganization(ctx context.Context, token, id string, write bool, clock func() time.Time, fn func(pgx.Tx, app.Organization, string) error) error {
	digest, err := app.SessionDigest(token)
	if err != nil {
		return err
	}
	return r.withSession(ctx, digest, clock, func(a *access) error {
		if !organization.ValidID(id) {
			return app.ErrOrganizationNotFound
		}
		org, err := a.Organization(ctx, id, write)
		if err != nil {
			return err
		}
		return fn(a.tx, org, a.user)
	})
}

func (r Sessions) withSession(ctx context.Context, digest [32]byte, clock func() time.Time, fn func(*access) error) error {
	return pgx.BeginFunc(ctx, r.DB, func(tx pgx.Tx) error {
		a := access{tx: tx}
		err := tx.QueryRow(ctx, "SELECT id::text FROM lock_session($1) id WHERE id IS NOT NULL", digest[:]).Scan(&a.user)
		if errors.Is(err, pgx.ErrNoRows) {
			return app.ErrUnauthorized
		}
		if err != nil {
			return err
		}
		if err = a.scope(ctx); err != nil {
			return err
		}
		a.now = clock()
		err = tx.QueryRow(ctx, `UPDATE user_sessions SET last_active_at=greatest(last_active_at,$3)
 WHERE user_id=$1 AND token_hash=$2 AND last_active_at>$4 AND created_at>$5 RETURNING id::text`,
			a.user, digest[:], a.now, a.now.Add(-app.IdleTimeout), a.now.Add(-app.SessionLifetime)).Scan(&a.current)
		if errors.Is(err, pgx.ErrNoRows) {
			return app.ErrUnauthorized
		}
		if err != nil {
			return err
		}
		return fn(&a)
	})
}

func (a *access) Profile(ctx context.Context) (app.Profile, error) {
	var p app.Profile
	err := a.tx.QueryRow(ctx, "SELECT name,email FROM users WHERE id=$1", a.user).Scan(&p.Name, &p.Email)
	return p, err
}

func (a *access) Rename(ctx context.Context, name string) error {
	if _, err := a.tx.Exec(ctx, "UPDATE users SET name=$2,updated_at=$3 WHERE id=$1", a.user, name, a.now); err != nil {
		return err
	}
	return a.event(ctx, "update_profile", a.current, true)
}

func (a *access) List(ctx context.Context) ([]app.Session, error) {
	rows, err := a.tx.Query(ctx, `SELECT id::text,device,browser,last_active_at,id=$2 FROM user_sessions
 WHERE user_id=$1 AND last_active_at>$3 AND created_at>$4 ORDER BY last_active_at DESC,id`,
		a.user, a.current, a.now.Add(-app.IdleTimeout), a.now.Add(-app.SessionLifetime))
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[app.Session])
}

func (a *access) Revoke(ctx context.Context, id string) (bool, error) {
	tag, err := a.tx.Exec(ctx, "DELETE FROM user_sessions WHERE user_id=$1 AND id::text=$2", a.user, id)
	if err != nil {
		return false, err
	}
	if tag.RowsAffected() == 0 {
		return false, app.ErrSessionNotFound
	}
	return id == a.current, a.event(ctx, "revoke_session", id, true)
}

func (a *access) Logout(ctx context.Context, all bool) error {
	action := "logout"
	if all {
		action = "logout_all"
	}
	if _, err := a.tx.Exec(ctx, "DELETE FROM user_sessions WHERE user_id=$1 AND ($2 OR id=$3)", a.user, all, a.current); err != nil {
		return err
	}
	return a.event(ctx, action, a.current, true)
}
