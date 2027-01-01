package voice

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	pb "github.com/AntonUpro/voice-ai-platform/proto/gen/go/platform/v1"
	"github.com/AntonUpro/voice-ai-platform/services/platform/internal/voice/repository/postgres"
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
	testIdentityMigration(t, db)
	app := applicationPool(t, db)
	defer app.Close()
	t.Run("isolation", func(t *testing.T) { testIsolation(t, db, app) })
	t.Run("profile_without_membership", func(t *testing.T) { testProfileWithoutMembership(t, db, app) })
	exercise(t, postgres.New(app))
	var id [16]byte
	if err := db.QueryRow(ctx, `SELECT admission FROM voice_calls WHERE organization_id=$1 AND scenario_version='delivery-v1'`, shopID).Scan(&id); err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct{ query, code string }{
		{`INSERT INTO users (name,email) VALUES ('Other','SHOP@example.invalid')`, "23505"},
		{`INSERT INTO memberships (organization_id,user_id,role) SELECT organization_id,user_id,'admin' FROM memberships`, "23505"},
		{`INSERT INTO memberships (organization_id,user_id,role) SELECT o.id,u.id,'owner' FROM organizations o JOIN users u ON o.name='shop' AND u.name='Other'`, "23505"},
		{`UPDATE memberships SET role='member'`, "23514"},
		{`UPDATE memberships SET role='viewer'`, "23503"},
		{`INSERT INTO organizations (name) VALUES ('No owner')`, "23503"},
		{`UPDATE voice_calls SET scenario_variables='{}' WHERE scenario_version='delivery-v1'`, "23514"},
		{`UPDATE voice_calls SET scenario_version='order-v1' WHERE scenario_version='delivery-v1'`, "23514"},
		{`UPDATE voice_scenario_versions SET graph='{}' WHERE version='delivery-v1'`, "23514"},
		{`INSERT INTO voice_calls (organization_id,call_id,admission,expires_at,scenario_version)
          VALUES ('22222222-2222-4222-8222-222222222222','foreign',gen_random_uuid(),now(),'delivery-v1')`, "23503"},
	} {
		_, err := db.Exec(ctx, test.query)
		var pgErr *pgconn.PgError
		if !errors.As(err, &pgErr) || pgErr.Code != test.code {
			t.Fatalf("expected %s, got %v", test.code, err)
		}
	}
	if _, err := db.Exec(ctx, `INSERT INTO voice_scenario_versions VALUES ('22222222-2222-4222-8222-222222222222','delivery-v1','{"start_node":"foreign"}')`); err != nil {
		t.Fatal(err)
	}
	exerciseConfig(t, postgres.New(app), id)
	t.Run("history", func(t *testing.T) { exerciseHistory(t, db, app) })
	var n int
	if err = db.QueryRow(ctx, `SELECT count(*) FROM voice_turns JOIN voice_calls USING (organization_id,session_id)
 WHERE organization_id=$1 AND intent='yes' AND finished_at IS NOT NULL`, shopID).Scan(&n); err != nil || n != 2 {
		t.Fatal(n, err)
	}
}

func exerciseHistory(t *testing.T, db, app *pgxpool.Pool) {
	ctx, c := testVoiceClient(t, postgres.New(app))
	ctx = metadata.AppendToOutgoingContext(ctx, "authorization", "Bearer test")
	var legacy int
	if err := db.QueryRow(ctx, `SELECT count(*) FROM voice_calls
 WHERE call_id='call' AND finished_at IS NOT NULL AND reason='completed'
 AND dialogue_outcome IS NULL AND terminal_node IS NULL`).Scan(&legacy); err != nil || legacy != 2 {
		t.Fatal("legacy results", legacy, err)
	}
	if _, err := db.Exec(ctx, `INSERT INTO voice_scenario_versions (organization_id,version,graph) VALUES ($1,'shop-v1',$2)`, shopID, finishGraph); err != nil {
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
    VALUES ($1,$2,gen_random_uuid(),now()+interval '10 minutes',$3) RETURNING admission`, shopID, tc.name, tc.version).Scan(&id)
			if err != nil {
				t.Fatal(err)
			}
			opened, err := c.Open(ctx, &pb.OpenRequest{OrganizationId: shopID, OwnerId: "owner", Admission: id[:]})
			if err != nil {
				t.Fatal(err)
			}
			f := &pb.FinishRequest{Key: &pb.SessionKey{OrganizationId: shopID, SessionId: opened.SessionId, OwnerId: "owner"},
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
    AND result_code IS NOT DISTINCT FROM CASE $5 WHEN 'declined' THEN 'refused' WHEN 'reschedule' THEN 'later' END
    AND result_name IS NOT DISTINCT FROM CASE $5 WHEN 'declined' THEN 'Отказ от заказа' WHEN 'reschedule' THEN 'Перенос доставки' END
    FROM voice_calls WHERE organization_id=$7 AND session_id=$1`,
				opened.SessionId, tc.intent, tc.reason, tc.outcome, tc.node, tc.version, shopID).Scan(&matches)
			if err != nil || !matches {
				t.Fatal("incorrect stored outcome", err)
			}
		})
	}
}
