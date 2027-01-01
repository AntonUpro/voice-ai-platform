package voice

import (
	"errors"
	"fmt"
	"os"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

func readSQL(t *testing.T, path string) string {
	t.Helper()
	sql, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(sql)
}

func testIdentityMigration(t *testing.T, db *pgxpool.Pool) {
	ctx := t.Context()
	conn, err := db.Acquire(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Release()
	exec := func(sql string) {
		t.Helper()
		if _, err := conn.Exec(ctx, sql); err != nil {
			t.Fatal(err)
		}
	}
	check := func(sql string) {
		t.Helper()
		var ok bool
		if err := conn.QueryRow(ctx, sql).Scan(&ok); err != nil || !ok {
			t.Fatal(sql, err)
		}
	}
	const dir = "../../../../migrations/"
	first := readSQL(t, dir+"001_voice.sql")
	second := readSQL(t, dir+"002_voice_scenarios.sql")
	third := readSQL(t, dir+"003_voice_outcomes.sql")
	identity := readSQL(t, dir+"004_identity.sql")

	exec("CREATE SCHEMA fresh; SET search_path TO fresh")
	exec(first)
	exec(second)
	exec(third)
	exec(identity)
	check(`SELECT NOT EXISTS (SELECT FROM users) AND NOT EXISTS (SELECT FROM organizations)`)
	exec(readSQL(t, "../../testdata/identity.sql"))
	exec(readSQL(t, "../../testdata/admissions.sql"))
	check(`SELECT count(*)=2 FROM voice_calls JOIN memberships USING (organization_id) WHERE role='owner'`)
	exec(`INSERT INTO users (name,email) VALUES ('Admin','admin@example.invalid');
 INSERT INTO memberships (organization_id,user_id,role)
 SELECT o.id,u.id,'admin' FROM organizations o CROSS JOIN users u WHERE u.name='Admin';
 BEGIN;
 UPDATE memberships SET role='viewer' WHERE role='owner';
 UPDATE memberships SET role='owner' WHERE role='admin';
 COMMIT;
 UPDATE memberships SET role='operator' WHERE role='viewer'`)
	check(`SELECT count(*)=1 FROM memberships JOIN users ON users.id=user_id WHERE role='owner' AND name='Admin'`)
	exec("RESET search_path")

	exec(first)
	exec(`INSERT INTO voice_calls (organization_id,call_id,admission,expires_at,scenario_version)
 VALUES ('shop','call','01000000-0000-0000-0000-000000000000',now()+interval '10 minutes','order-v1'),
 ('other','call','02000000-0000-0000-0000-000000000000',now()+interval '10 minutes','order-v1')`)
	exec(second)
	exec(`UPDATE voice_calls SET session_id='legacy',owner_id='old',pinned_version='order-v1',
 opened_at=now(),finished_at=now(),intent='no',reason='completed',model_failed=false
 WHERE organization_id='other' AND call_id='call'`)
	exec(third)
	exec(`INSERT INTO voice_scenario_versions VALUES
 ('shop','v1','{"name":"shop"}'), ('other','v1','{"name":"other"}');
 INSERT INTO voice_calls (organization_id,call_id,admission,expires_at,scenario_version,scenario_variables,
 session_id,owner_id,pinned_version,opened_at,finished_at,intent,reason,model_failed,dialogue_outcome,terminal_node)
 SELECT organization_id,'shared',gen_random_uuid(),now(),version,graph::jsonb,
 'session-'||organization_id,'connection-'||organization_id,version,now(),now(),'no','completed',false,'finish','declined'
 FROM voice_scenario_versions;
 INSERT INTO voice_turns SELECT organization_id,session_id,1,'caller','answer-'||organization_id
 FROM voice_calls WHERE session_id IS NOT NULL`)

	// Snapshot every history field except the key that changes type.
	const history = `SELECT %s AS legacy_id, to_jsonb(c)-'organization_id' AS call,
 to_jsonb(v)-'organization_id' AS version, to_jsonb(t)-'organization_id' AS turn
 FROM voice_calls c LEFT JOIN voice_scenario_versions v
 ON (c.organization_id,c.graph_version)=(v.organization_id,v.version)
 LEFT JOIN voice_turns t ON (c.organization_id,c.session_id)=(t.organization_id,t.session_id)`
	exec("CREATE TEMP TABLE original AS " + fmt.Sprintf(history, "c.organization_id"))
	exec(`CREATE TEMP TABLE identity_owners (legacy_id text, organization_id uuid, owner_email text, owner_name text);
 INSERT INTO identity_owners VALUES ('shop','11111111-1111-4111-8111-111111111111','shop@example.invalid','Shop')`)
	_, err = conn.Exec(ctx, identity)
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != "P0001" {
		t.Fatalf("incomplete mapping: %v", err)
	}
	exec("ROLLBACK")
	check(`SELECT to_regclass('users') IS NULL AND to_regclass('organizations') IS NULL
 AND count(*)=4 FROM voice_calls WHERE organization_id IN ('shop','other')`)
	exec(`INSERT INTO identity_owners VALUES ('other','22222222-2222-4222-8222-222222222222','other@example.invalid','Other')`)
	exec(identity)
	check(`SELECT count(*)=2 AND bool_and(u.email=o.name||'@example.invalid' AND o.timezone='Europe/Moscow'
 AND u.password_hash IS NULL) FROM organizations o JOIN memberships m ON m.organization_id=o.id
 JOIN users u ON u.id=m.user_id WHERE role='owner'`)
	check("WITH migrated AS (" + fmt.Sprintf(history, "o.name") + ` JOIN organizations o ON o.id=c.organization_id)
 SELECT NOT EXISTS ((TABLE original EXCEPT ALL TABLE migrated) UNION ALL (TABLE migrated EXCEPT ALL TABLE original))`)
	for _, id := range []string{shopID, otherID} {
		for _, query := range []string{
			`UPDATE voice_calls SET scenario_variables='{}' WHERE organization_id=$1 AND call_id='shared'`,
			`DELETE FROM voice_scenario_versions WHERE organization_id=$1 AND version='v1'`,
		} {
			if _, err := conn.Exec(ctx, query, id); !errors.As(err, &pgErr) || pgErr.Code != "23514" {
				t.Fatal(query, err)
			}
		}
	}
	exec(readSQL(t, dir+"021_call_results.sql"))
	exec(readSQL(t, "../../testdata/admissions.sql"))
}
