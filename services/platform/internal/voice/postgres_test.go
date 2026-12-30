package voice

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Run against an empty, disposable database only.
func TestPostgresVoice(t *testing.T) {
	url := os.Getenv("VOICE_TEST_DATABASE_URL")
	if url == "" {
		t.Skip("requires disposable PostgreSQL database")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	db, err := pgxpool.New(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	migration, err := os.ReadFile("../../../../migrations/001_voice.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec(ctx, string(migration)); err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec(ctx, `INSERT INTO voice_calls (organization_id,call_id,admission,expires_at,scenario_version)
 VALUES ('shop','call','01000000-0000-0000-0000-000000000000',now()+interval '10 minutes','order-v1'),
 ('other','call','02000000-0000-0000-0000-000000000000',now()+interval '10 minutes','order-v1')`); err != nil {
		t.Fatal(err)
	}
	exercise(t, postgres{db})
	var n int
	if err = db.QueryRow(ctx, `SELECT count(*) FROM voice_turns JOIN voice_calls USING (organization_id,session_id)
 WHERE organization_id='shop' AND intent='yes' AND finished_at IS NOT NULL`).Scan(&n); err != nil || n != 2 {
		t.Fatal(n, err)
	}
}
