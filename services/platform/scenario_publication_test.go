package main

import (
	"bytes"
	"context"
	"os"
	"reflect"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/AntonUpro/voice-ai-platform/internal/dialogue"
	agents "github.com/AntonUpro/voice-ai-platform/services/platform/internal/agents/application"
	agentdomain "github.com/AntonUpro/voice-ai-platform/services/platform/internal/agents/domain"
	agentpg "github.com/AntonUpro/voice-ai-platform/services/platform/internal/agents/repository/postgres"
	"github.com/AntonUpro/voice-ai-platform/services/platform/internal/dbscope"
	identity "github.com/AntonUpro/voice-ai-platform/services/platform/internal/identity/application"
	"github.com/AntonUpro/voice-ai-platform/services/platform/internal/identity/repository/postgres"
	scenarios "github.com/AntonUpro/voice-ai-platform/services/platform/internal/scenarios/application"
	"github.com/AntonUpro/voice-ai-platform/services/platform/internal/scenarios/domain"
	scenariopg "github.com/AntonUpro/voice-ai-platform/services/platform/internal/scenarios/repository/postgres"
	voice "github.com/AntonUpro/voice-ai-platform/services/platform/internal/voice/application"
	voicedomain "github.com/AntonUpro/voice-ai-platform/services/platform/internal/voice/domain"
	voicepg "github.com/AntonUpro/voice-ai-platform/services/platform/internal/voice/repository/postgres"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Run against the disposable database of services/platform/testdata/acceptance.sh.
// It connects as voice_app, like Platform does.
func TestPostgresScenarioPublication(t *testing.T) {
	url := os.Getenv("PLATFORM_BENCH_DATABASE_URL")
	if url == "" {
		t.Skip("requires disposable PostgreSQL database")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	db, err := pgxpool.New(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	repo := postgres.Sessions{DB: db}
	sessions := identity.Sessions{Repository: repo, Now: time.Now}
	svc := scenarios.Service{Repository: scenariopg.Repository{Sessions: repo, Now: time.Now}}

	token := signedInUser(t, ctx, db, repo)
	org, err := sessions.CreateOrganization(ctx, token, "Shop", "")
	if err != nil {
		t.Fatal(err)
	}
	create := func(title string) scenarios.Draft {
		t.Helper()
		d, err := svc.Create(ctx, token, org.ID, domain.OrderTemplate, title, "")
		if err != nil {
			t.Fatal(err)
		}
		return d
	}
	publish := func(d scenarios.Draft) scenarios.Draft {
		t.Helper()
		out, err := svc.Publish(ctx, token, org.ID, d.ID, d.Revision, "выпуск")
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	inOrganization := func(id string, fn func(pgx.Tx) error) error { return dbscope.Organization(ctx, db, id, fn) }
	graphOf := func(id, graphID string) (text string) {
		t.Helper()
		err := inOrganization(id, func(tx pgx.Tx) error {
			return tx.QueryRow(ctx, `SELECT graph FROM voice_scenario_versions WHERE organization_id=$1 AND version=$2`, id, graphID).Scan(&text)
		})
		if err != nil {
			t.Fatal(err)
		}
		return text
	}
	// call provisions a call and reads what the voice path loads for it.
	call := func(id, version string) (voicedomain.Call, [16]byte) {
		t.Helper()
		var admission [16]byte
		err := inOrganization(id, func(tx pgx.Tx) error {
			return tx.QueryRow(ctx, `INSERT INTO voice_calls (organization_id,call_id,admission,expires_at,scenario_version)
 VALUES ($1,gen_random_uuid(),gen_random_uuid(),now()+interval '1 hour',$2) RETURNING admission`, id, version).Scan(&admission)
		})
		if err != nil {
			t.Fatal(err)
		}
		return opened(t, ctx, db, id, admission), admission
	}

	shop, delivery := create("Заказы"), create("Доставка")
	shop, delivery = publish(shop), publish(delivery)
	if shop.Published.Number != 1 || delivery.Published.Number != 1 || shop.Published.GraphID == delivery.Published.GraphID {
		t.Fatal("two scenarios need distinct v1 graphs:", shop.Published.GraphID, delivery.Published.GraphID)
	}
	v1 := graphOf(org.ID, shop.Published.GraphID)
	if _, err := dialogue.Compile([]byte(v1)); err != nil {
		t.Fatal("the voice path cannot compile the released graph:", err)
	}
	oldCall, oldAdmission := call(org.ID, shop.Published.GraphID)
	if oldCall.Graph == nil || string(oldCall.Graph) != v1 {
		t.Fatal("the call did not receive the released graph")
	}

	draftSelection := scenarios.Selection{ScenarioID: shop.ID, TestOnly: true}
	beforeEdit, err := svc.PrepareLaunch(ctx, token, org.ID, draftSelection)
	if err != nil || beforeEdit.ScenarioRevision != shop.Revision {
		t.Fatal("initial test snapshot", err)
	}

	// A second release leaves v1, its graph and its calls as they were.
	texts := domain.Order().Texts()
	texts.Greeting = "Другое приветствие"
	edited, err := svc.Update(ctx, token, org.ID, scenarios.Edit{ID: shop.ID, Title: shop.Title, ExpectedRevision: shop.Revision, Mode: "hybrid", Texts: &texts})
	if err != nil {
		t.Fatal(err)
	}
	second := publish(edited)
	if second.Published.Number != 2 || second.Published.GraphID == shop.Published.GraphID {
		t.Fatal(second.Published)
	}
	if graphOf(org.ID, shop.Published.GraphID) != v1 || graphOf(org.ID, second.Published.GraphID) == v1 {
		t.Fatal("publishing v2 changed v1 or reused its graph")
	}
	afterEdit, err := svc.PrepareLaunch(ctx, token, org.ID, draftSelection)
	if err != nil || afterEdit.ScenarioRevision != edited.Revision || afterEdit.Scenario.Mode != "hybrid" {
		t.Fatal("new test snapshot", err)
	}
	if beforeEdit.Scenario.Mode != "scripted" || !bytes.Equal(beforeEdit.Scenario.Graph, shop.Graph) || bytes.Equal(beforeEdit.Scenario.Graph, afterEdit.Scenario.Graph) {
		t.Fatal("test snapshot changed with the draft")
	}
	t.Run("launch versions", func(t *testing.T) {
		models, err := loadCatalog("", "")
		if err != nil {
			t.Fatal(err)
		}
		svc.Models = models
		agentService := agents.Service{Repository: agentpg.Repository{Sessions: repo, Now: time.Now}, Models: models}
		a, err := agentService.Save(ctx, token, org.ID, agents.Agent{Title: "Shop", Name: "Анна", Speech: &agentdomain.Speech{Language: "ru", Voice: "aidar", TTS: "silero-v5-6-ru", ASR: "whisper-small", LLM: "rusmind-4.7"}})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := agentService.Publish(ctx, token, org.ID, a.ID, a.Revision, ""); err != nil {
			t.Fatal(err)
		}
		if err := svc.ChangeLink(ctx, token, org.ID, a.ID, shop.ID, "connect"); err != nil {
			t.Fatal(err)
		}
		a.Name = "Мария"
		if _, err := agentService.Save(ctx, token, org.ID, a); err != nil {
			t.Fatal(err)
		}
		q := scenarios.Selection{AgentID: a.ID, ScenarioID: shop.ID, AgentVersion: 1, ScenarioVersion: 1}
		t.Run("hybrid replay", func(t *testing.T) {
			chat := svc
			var calls atomic.Int32
			var id string
			chat.Classify = func(ctx context.Context, model, hint string, question dialogue.Question, text string) (dialogue.Intent, int, error) {
				calls.Add(1)
				// A second transaction can lock this exact row during inference.
				err := dbscope.Organization(ctx, db, org.ID, func(tx pgx.Tx) error {
					// A duplicate may briefly hold the row while checking its receipt.
					if _, err := tx.Exec(ctx, "SET LOCAL lock_timeout='2s'"); err != nil {
						return err
					}
					var got string
					return tx.QueryRow(ctx, "SELECT id::text FROM simulations WHERE organization_id=$1 AND id=$2 FOR UPDATE", org.ID, id).Scan(&got)
				})
				if err != nil {
					t.Error(err)
				}
				return dialogue.Yes, 23, nil
			}
			for _, version := range []int32{1, 2} {
				selection := q
				selection.ScenarioVersion = version
				start, p, err := chat.StartSimulation(ctx, token, org.ID, selection, nil)
				if err != nil || p != nil || start.ID == "" {
					t.Fatal(start, p, err)
				}
				id = start.ID
				event := scenarios.SimulationEvent{ID: "answer", Kind: "text", Text: "заберу"}
				var group sync.WaitGroup
				var states [3]scenarios.SimulationState
				for i := range states {
					group.Go(func() {
						result, err := chat.SendSimulationEvent(ctx, token, org.ID, id, event)
						if err != nil {
							t.Error(err)
						}
						states[i] = result
					})
				}
				group.Wait()
				for _, state := range states {
					if !reflect.DeepEqual(state, states[0]) || state.Position != 1 || state.ModelFailed || (version == 2) != (state.Outcome == "finish") {
						t.Fatal(states)
					}
				}
				if calls.Load() != version-1 {
					t.Fatal("classification count", calls.Load())
				}
			}
			var tokens int
			err := dbscope.Organization(ctx, db, org.ID, func(tx pgx.Tx) error {
				return tx.QueryRow(ctx, "SELECT sum(quantity) FROM testing_model_usage WHERE organization_id=$1 AND purpose='text_simulation' AND unit='token' AND model=$2", org.ID, a.Speech.LLM).Scan(&tokens)
			})
			if err != nil || tokens != 23 {
				t.Fatal(tokens, err)
			}
		})
		for i, m := range models {
			if m.ID == a.Speech.LLM {
				models[i].UnavailableReason = "Профилактика"
			}
		}
		pinned, err := svc.PrepareLaunch(ctx, token, org.ID, q)
		if err != nil || pinned.Agent.Name != "Анна" || pinned.GraphID != shop.Published.GraphID || pinned.Scenario.Mode != "scripted" {
			t.Fatal("published pair", err)
		}
		q.TestOnly = true
		q.AgentVersion = 0
		mixed, err := svc.PrepareLaunch(ctx, token, org.ID, q)
		if err != nil || mixed.Agent.Name != "Мария" || mixed.AgentRevision != 2 || mixed.GraphID != pinned.GraphID {
			t.Fatal("mixed snapshot", err)
		}
		q.AgentVersion, q.ScenarioVersion = 1, 2
		if _, err := svc.PrepareLaunch(ctx, token, org.ID, q); err != scenarios.Incompatibility("Модель rusmind-4.7 недоступна. Профилактика") {
			t.Fatal("Hybrid must recheck the pinned LLM", err)
		}
	})
	var modes []string
	err = inOrganization(org.ID, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT array_agg(configuration->>'Mode' ORDER BY number) FROM scenario_versions WHERE scenario_id=$1`, shop.ID).Scan(&modes)
	})
	if err != nil || len(modes) != 2 || modes[0] != "scripted" || modes[1] != "hybrid" {
		t.Fatal("each version keeps its own mode:", modes, err)
	}
	// The application role cannot rewrite a release.
	err = inOrganization(org.ID, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `UPDATE scenario_versions SET comment='x'`)
		return err
	})
	if pg, ok := err.(*pgconn.PgError); !ok || pg.Code != "42501" {
		t.Fatal("versions must stay append-only:", err)
	}
	for _, archived := range []bool{true, false} {
		var attempts sync.WaitGroup
		for range 3 {
			attempts.Go(func() {
				if err := svc.SetArchived(ctx, token, org.ID, shop.ID, archived); err != nil {
					t.Error(err)
				}
			})
		}
		attempts.Wait()
		action := "unarchive_scenario"
		if archived {
			action = "archive_scenario"
			if _, err := svc.PrepareLaunch(ctx, token, org.ID, draftSelection); err != scenarios.ErrNotFound {
				t.Fatal("archived scenario test", err)
			}
		}
		events := scenarioEvents(t, ctx, sessions, token, org.ID, shop.ID, action)
		if len(events) != 1 || events[0] != 2 {
			t.Fatal("concurrent archive requests must produce one event", action, events)
		}
		if err := svc.Delete(ctx, token, org.ID, shop.ID, second.Revision); err != scenarios.ErrState {
			t.Fatal("published scenario must survive deletion", err)
		}
		if pinned := opened(t, ctx, db, org.ID, oldAdmission); string(pinned.Graph) != v1 || pinned.Version != shop.Published.GraphID {
			t.Fatal("archive transition broke the call's v1 reference")
		}
	}
	again, _ := call(org.ID, shop.Published.GraphID)
	if string(again.Graph) != v1 {
		t.Fatal("v1 cannot be opened after v2")
	}
	if pinned := opened(t, ctx, db, org.ID, oldAdmission); string(pinned.Graph) != v1 || pinned.Version != shop.Published.GraphID {
		t.Fatal("the earlier call lost its graph")
	}
	builtin, _ := call(org.ID, "order-v1")
	if builtin.Version != "order-v1" || len(builtin.Graph) != 0 {
		t.Fatal("order-v1 is embedded and has no stored graph:", builtin.Version)
	}

	// A failure while writing any part of a release writes nothing at all.
	broken := create("Сбой")
	err = inOrganization(org.ID, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `INSERT INTO voice_scenario_versions (organization_id,version,graph) VALUES ($1,'scenario-'||$2::text||'-v1','{}')`, org.ID, broken.ID)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Publish(ctx, token, org.ID, broken.ID, broken.Revision, ""); err == nil {
		t.Fatal("publication succeeded over a taken graph ID")
	}
	after, err := svc.Get(ctx, token, org.ID, broken.ID)
	if err != nil || after.Published != nil || after.Version != 0 || graphOf(org.ID, "scenario-"+broken.ID+"-v1") != "{}" || len(publications(t, ctx, sessions, token, org.ID, broken.ID)) != 0 {
		t.Fatal("a failed publication left state behind:", after.Published, err)
	}
	var orphans int
	err = inOrganization(org.ID, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT count(*) FROM scenario_versions WHERE scenario_id=$1`, broken.ID).Scan(&orphans)
	})
	if err != nil || orphans != 0 {
		t.Fatal("a failed publication left a version:", orphans, err)
	}

	// Concurrent confirmations of one reviewed revision make one version and one event.
	raced := create("Гонка")
	var wg sync.WaitGroup
	results := make([]scenarios.Draft, 4)
	errs := make([]error, len(results))
	for i := range results {
		wg.Go(func() { results[i], errs[i] = svc.Publish(ctx, token, org.ID, raced.ID, raced.Revision, "") })
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil || results[i].Published == nil || results[i].Published.Number != 1 {
			t.Fatal("concurrent confirmation failed:", err)
		}
	}
	if events := publications(t, ctx, sessions, token, org.ID, raced.ID); len(events) != 1 || events[0] != 1 {
		t.Fatal("expected one publication event, got", events)
	}

	// Another organization sees and changes nothing.
	otherToken := signedInUser(t, ctx, db, repo)
	other, err := sessions.CreateOrganization(ctx, otherToken, "Other", "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Publish(ctx, otherToken, other.ID, shop.ID, 1, ""); err != scenarios.ErrNotFound {
		t.Fatal("foreign scenario published:", err)
	}
	if _, err := svc.Publish(ctx, otherToken, org.ID, shop.ID, 1, ""); err == nil {
		t.Fatal("published through a foreign organization")
	}
	var visible int
	err = inOrganization(other.ID, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT (SELECT count(*) FROM scenario_versions)+(SELECT count(*) FROM voice_scenario_versions)`).Scan(&visible)
	})
	if err != nil || visible != 0 {
		t.Fatal("another organization sees released graphs:", visible, err)
	}
}

// opened reads the call the way Open does: the graph is pinned by the call.
func opened(t *testing.T, ctx context.Context, db *pgxpool.Pool, org string, admission [16]byte) voicedomain.Call {
	t.Helper()
	var out voicedomain.Call
	err := voicepg.New(db).Update(ctx, voice.Lookup{Organization: org, Admission: admission, LoadScenario: true}, func(c *voicedomain.Call) error {
		out = *c
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// publications lists the version numbers in publish_scenario events of one scenario.
func publications(t *testing.T, ctx context.Context, sessions identity.Sessions, token, org, id string) []int32 {
	t.Helper()
	return scenarioEvents(t, ctx, sessions, token, org, id, "publish_scenario")
}

func scenarioEvents(t *testing.T, ctx context.Context, sessions identity.Sessions, token, org, id, action string) (numbers []int32) {
	t.Helper()
	page, err := sessions.ListAuditEvents(ctx, token, org, 100, "")
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range page.Events {
		if e.Action == action && e.ObjectID == id && e.ObjectType == "scenario" && e.ObjectVersion != nil {
			numbers = append(numbers, *e.ObjectVersion)
		}
	}
	return numbers
}
