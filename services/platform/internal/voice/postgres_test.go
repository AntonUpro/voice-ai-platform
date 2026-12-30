package voice

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	pb "github.com/AntonUpro/voice-ai-platform/proto/gen/go/platform/v1"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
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
	// Upgrade with pre-existing order-v1 calls.
	for _, file := range []string{"../../../../migrations/002_voice_scenarios.sql", "../../testdata/admissions.sql"} {
		sql, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = db.Exec(ctx, string(sql)); err != nil {
			t.Fatal(err)
		}
	}
	// Keep a completed call from before the dialogue fields existed.
	if _, err := db.Exec(ctx, `UPDATE voice_calls SET session_id='legacy',owner_id='old',pinned_version='order-v1',
 opened_at=now(),finished_at=now(),intent='no',reason='completed',model_failed=false
 WHERE organization_id='other' AND call_id='call'`); err != nil {
		t.Fatal(err)
	}
	migration, err = os.ReadFile("../../../../migrations/003_voice_outcomes.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec(ctx, string(migration)); err != nil {
		t.Fatal(err)
	}
	exercise(t, postgres{db})
	var id [16]byte
	if err := db.QueryRow(ctx, `SELECT admission FROM voice_calls WHERE organization_id='shop' AND scenario_version='delivery-v1'`).Scan(&id); err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct{ query, code string }{
		{`UPDATE voice_calls SET scenario_variables='{}' WHERE scenario_version='delivery-v1'`, "23514"},
		{`UPDATE voice_calls SET scenario_version='order-v1' WHERE scenario_version='delivery-v1'`, "23514"},
		{`UPDATE voice_scenario_versions SET graph='{}' WHERE version='delivery-v1'`, "23514"},
		{`INSERT INTO voice_calls (organization_id,call_id,admission,expires_at,scenario_version)
          VALUES ('other','foreign',gen_random_uuid(),now(),'delivery-v1')`, "23503"},
	} {
		_, err := db.Exec(ctx, test.query)
		var pgErr *pgconn.PgError
		if !errors.As(err, &pgErr) || pgErr.Code != test.code {
			t.Fatalf("expected %s, got %v", test.code, err)
		}
	}
	if _, err := db.Exec(ctx, `INSERT INTO voice_scenario_versions VALUES ('other','delivery-v1','{"start_node":"foreign"}')`); err != nil {
		t.Fatal(err)
	}
	exerciseConfig(t, postgres{db}, id)
	t.Run("history", func(t *testing.T) { exerciseHistory(t, db) })
	var n int
	if err = db.QueryRow(ctx, `SELECT count(*) FROM voice_turns JOIN voice_calls USING (organization_id,session_id)
 WHERE organization_id='shop' AND intent='yes' AND finished_at IS NOT NULL`).Scan(&n); err != nil || n != 2 {
		t.Fatal(n, err)
	}
}

func exerciseHistory(t *testing.T, db *pgxpool.Pool) {
	ctx, c := testVoiceClient(t, postgres{db})
	ctx = metadata.AppendToOutgoingContext(ctx, "authorization", "Bearer test")
	var legacy int
	if err := db.QueryRow(ctx, `SELECT count(*) FROM voice_calls
 WHERE call_id='call' AND finished_at IS NOT NULL AND reason='completed'
 AND dialogue_outcome IS NULL AND terminal_node IS NULL`).Scan(&legacy); err != nil || legacy != 2 {
		t.Fatal("legacy results", legacy, err)
	}
	if _, err := db.Exec(ctx, `INSERT INTO voice_scenario_versions (organization_id,version,graph) VALUES ('shop','shop-v1',$1)`, finishGraph); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ name, version, intent, reason, outcome, node string }{
		{"builtin", "order-v1", "yes", "completed", "finish", "accepted"},
		{"decline", "shop-v1", "no", "completed", "finish", "declined"},
		{"reschedule", "shop-v1", "no", "completed", "finish", "reschedule"},
		{"before", "shop-v1", "", "disconnected", "", ""},
		{"during", "shop-v1", "no", "disconnected", "finish", "reschedule"},
		{"steps", "shop-v1", "unknown", "completed", "max_steps", ""},
		{"clarifications", "shop-v1", "unknown", "completed", "max_clarifications", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var id [16]byte
			err := db.QueryRow(ctx, `INSERT INTO voice_calls (organization_id,call_id,admission,expires_at,scenario_version)
    VALUES ('shop',$1,gen_random_uuid(),now()+interval '10 minutes',$2) RETURNING admission`, tc.name, tc.version).Scan(&id)
			if err != nil {
				t.Fatal(err)
			}
			opened, err := c.Open(ctx, &pb.OpenRequest{OrganizationId: "shop", OwnerId: "owner", Admission: id[:]})
			if err != nil {
				t.Fatal(err)
			}
			f := &pb.FinishRequest{Key: &pb.SessionKey{OrganizationId: "shop", SessionId: opened.SessionId, OwnerId: "owner"},
				Intent: tc.intent, Reason: tc.reason, DialogueOutcome: tc.outcome, TerminalNode: tc.node}
			for range 2 {
				if _, err := c.Finish(ctx, f); err != nil {
					t.Fatal(err)
				}
			}
			if tc.node == "declined" {
				f.TerminalNode = "reschedule"
			} else if tc.outcome == "max_steps" {
				f.DialogueOutcome = "max_clarifications"
			} else {
				f.ModelFailed = true
			}
			if _, err := c.Finish(ctx, f); status.Code(err) != codes.AlreadyExists {
				t.Fatal("conflicting retry", err)
			}
			var matches bool
			err = db.QueryRow(ctx, `SELECT pinned_version=$6 AND finished_at IS NOT NULL AND NOT model_failed
    AND intent=$2 AND reason=$3 AND dialogue_outcome IS NOT DISTINCT FROM nullif($4,'')
    AND terminal_node IS NOT DISTINCT FROM nullif($5,'')
    FROM voice_calls WHERE organization_id='shop' AND session_id=$1`,
				opened.SessionId, tc.intent, tc.reason, tc.outcome, tc.node, tc.version).Scan(&matches)
			if err != nil || !matches {
				t.Fatal("incorrect stored outcome", err)
			}
		})
	}
}
