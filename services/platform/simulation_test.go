package main

import (
	"context"
	"errors"
	"os"
	"reflect"
	"sync"
	"testing"
	"time"

	agents "github.com/AntonUpro/voice-ai-platform/services/platform/internal/agents/application"
	agentpg "github.com/AntonUpro/voice-ai-platform/services/platform/internal/agents/repository/postgres"
	"github.com/AntonUpro/voice-ai-platform/services/platform/internal/dbscope"
	identity "github.com/AntonUpro/voice-ai-platform/services/platform/internal/identity/application"
	"github.com/AntonUpro/voice-ai-platform/services/platform/internal/identity/repository/postgres"
	scenarios "github.com/AntonUpro/voice-ai-platform/services/platform/internal/scenarios/application"
	"github.com/AntonUpro/voice-ai-platform/services/platform/internal/scenarios/domain"
	scenariopg "github.com/AntonUpro/voice-ai-platform/services/platform/internal/scenarios/repository/postgres"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Run against the disposable database of services/platform/testdata/acceptance.sh as voice_app.
func TestPostgresSimulation(t *testing.T) {
	url := os.Getenv("PLATFORM_BENCH_DATABASE_URL")
	if url == "" {
		t.Skip("requires disposable PostgreSQL database")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		t.Fatal(err)
	}
	cfg.MaxConns = 1
	db, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	repo := postgres.Sessions{DB: db}
	sessions := identity.Sessions{Repository: repo, Now: time.Now}
	now := time.Now().UTC().Truncate(time.Second)
	clock := func() time.Time { return now }
	storage := scenariopg.Repository{Sessions: repo, Now: time.Now}
	svc := scenarios.Service{Repository: storage, Now: clock}
	second, err := pgxpool.New(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer second.Close()
	peer := scenarios.Service{Repository: scenariopg.Repository{Sessions: postgres.Sessions{DB: second}, Now: time.Now}, Now: clock}
	token, otherToken := signedInUser(t, ctx, db, repo), signedInUser(t, ctx, db, repo)
	org, err := sessions.CreateOrganization(ctx, token, "Магазин", "")
	if err != nil {
		t.Fatal(err)
	}
	other, err := sessions.CreateOrganization(ctx, otherToken, "Другой", "")
	if err != nil {
		t.Fatal(err)
	}
	draft, err := svc.Create(ctx, token, org.ID, domain.OrderTemplate, "Заказы", "")
	if err != nil {
		t.Fatal(err)
	}
	q := scenarios.Selection{ScenarioID: draft.ID, TestOnly: true}
	start := func() scenarios.SimulationState {
		t.Helper()
		s, problem, err := svc.StartSimulation(ctx, token, org.ID, q, nil)
		if err != nil || problem != nil || s.ID == "" || s.Text == "" {
			t.Fatal(s, problem, err)
		}
		return s
	}
	send := func(tok, orgID, id string, e scenarios.SimulationEvent) (scenarios.SimulationState, error) {
		return svc.SendSimulationEvent(ctx, tok, orgID, id, e)
	}
	count := func(orgID, table string) (n int) {
		t.Helper()
		err := dbscope.Organization(ctx, db, orgID, func(tx pgx.Tx) error {
			return tx.QueryRow(ctx, "SELECT count(*) FROM "+table).Scan(&n)
		})
		if err != nil {
			t.Fatal(err)
		}
		return n
	}

	events := count(org.ID, "organization_events")
	s := start()
	clarify, err := send(token, org.ID, s.ID, scenarios.SimulationEvent{Kind: "text", Text: "не знаю"})
	if err != nil || clarify.Outcome != "" || clarify.Text == s.Text {
		t.Fatal("the stored position did not advance", clarify, err)
	}
	// A new Platform connection continues from the stored step.
	end, err := send(token, org.ID, s.ID, scenarios.SimulationEvent{Kind: "text", Text: "нет"})
	if err != nil || end.Outcome != "finish" || end.Result == nil || end.Result.Code != "order_declined" || end.ID != "" {
		t.Fatal(end, err)
	}

	s = start()
	if _, err := send(otherToken, other.ID, s.ID, scenarios.SimulationEvent{Kind: "silence"}); !errors.Is(err, scenarios.ErrNotFound) {
		t.Fatal("another organization continued the test", err)
	}
	if count(other.ID, "simulations") != 0 || count(org.ID, "simulations") != 1 {
		t.Fatal("row security leaked simulations")
	}
	// Both answers target the same step. The row lock admits one of them.
	var wg sync.WaitGroup
	results := make([]error, 2)
	for i := range results {
		wg.Go(func() {
			_, results[i] = send(token, org.ID, s.ID, scenarios.SimulationEvent{Kind: "text", Text: "да"})
		})
	}
	wg.Wait()
	if (results[0] == nil) == (results[1] == nil) || !errors.Is(errors.Join(results...), scenarios.ErrNotFound) {
		t.Fatal("concurrent answers", results)
	}

	s = start()
	if err := svc.StopSimulation(ctx, token, org.ID, s.ID); err != nil {
		t.Fatal(err)
	}
	if err := svc.StopSimulation(ctx, token, org.ID, s.ID); !errors.Is(err, scenarios.ErrNotFound) {
		t.Fatal("stop must release the state", err)
	}
	if count(org.ID, "simulations") != 0 || count(org.ID, "voice_calls") != 0 || count(org.ID, "organization_events") != events {
		t.Fatal("a simulation left calls, events or state behind")
	}

	// Requests on two independent Platform pools race for a non-terminal step.
	s = start()
	var replies [2]scenarios.SimulationState
	for i, instance := range []scenarios.Service{svc, peer} {
		wg.Go(func() {
			replies[i], results[i] = instance.SendSimulationEvent(ctx, token, org.ID, s.ID, scenarios.SimulationEvent{ID: []string{"a", "b"}[i], Kind: "repeat"})
		})
	}
	wg.Wait()
	if (results[0] == nil) == (results[1] == nil) || !errors.Is(errors.Join(results...), scenarios.ErrEventConflict) || replies[0].Position != 1 || !reflect.DeepEqual(replies[0], replies[1]) {
		t.Fatal("conflict state", results, replies)
	}
	winner := "a"
	if results[1] == nil {
		winner = "b"
	}
	finished, err := peer.SendSimulationEvent(ctx, token, org.ID, s.ID, scenarios.SimulationEvent{ID: "end", Kind: "text", Text: "да", Position: 1})
	if err != nil || finished.Outcome != "finish" {
		t.Fatal(finished, err)
	}
	replay, err := send(token, org.ID, s.ID, scenarios.SimulationEvent{ID: winner, Kind: "repeat"})
	if err != nil || !reflect.DeepEqual(replay, replies[0]) {
		t.Fatal("old receipt", replay, err)
	}
	// Finished receipts don't consume a place. Stop releases one immediately.
	for range 4 {
		start()
	}
	for i, instance := range []scenarios.Service{svc, peer} {
		wg.Go(func() { replies[i], _, results[i] = instance.StartSimulation(ctx, token, org.ID, q, nil) })
	}
	wg.Wait()
	if (results[0] == nil) == (results[1] == nil) || !errors.As(errors.Join(results...), new(scenarios.Incompatibility)) {
		t.Fatal("last slot", results)
	}
	last := replies[0]
	if results[0] != nil {
		last = replies[1]
	}
	if err := svc.StopSimulation(ctx, token, org.ID, last.ID); err != nil {
		t.Fatal(err)
	}
	last = start()
	now = now.Add(30 * time.Minute)
	if _, err := send(token, org.ID, last.ID, scenarios.SimulationEvent{ID: "late", Kind: "repeat"}); !errors.Is(err, scenarios.ErrNotFound) {
		t.Fatal("expired state", err)
	}
	fresh := start()
	foreign, err := svc.Create(ctx, otherToken, other.ID, domain.OrderTemplate, "Другие заказы", "")
	if err != nil {
		t.Fatal(err)
	}
	otherState, problem, err := svc.StartSimulation(ctx, otherToken, other.ID, scenarios.Selection{ScenarioID: foreign.ID, TestOnly: true}, nil)
	if err != nil || problem != nil {
		t.Fatal(problem, err)
	}
	if count(org.ID, "simulations") != 7 {
		t.Fatal("expiry must free places before cleanup")
	}
	cleanup := scenarios.Cleanup{Repository: storage, Now: clock}
	for {
		found, err := cleanup.Process(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if !found {
			break
		}
	}
	if count(org.ID, "simulations") != 1 || count(other.ID, "simulations") != 1 {
		t.Fatal("cleanup or RLS")
	}
	var n int
	if err := db.QueryRow(ctx, "SELECT count(*) FROM simulations").Scan(&n); err != nil || n != 0 {
		t.Fatal("scope survived connection reuse", n, err)
	}
	if err := svc.StopSimulation(ctx, otherToken, other.ID, otherState.ID); err != nil {
		t.Fatal(err)
	}
	if err := svc.StopSimulation(ctx, token, org.ID, fresh.ID); err != nil {
		t.Fatal(err)
	}

	t.Run("organization limits", func(t *testing.T) {
		limits := agents.Service{Repository: agentpg.Repository{Sessions: repo, Now: time.Now}}
		cap := agents.TestingLimits{Agents: 1, Scenarios: 2, Simulations: 1}
		if err := limits.UpdateTestingLimits(ctx, token, org.ID, cap); err != nil {
			t.Fatal(err)
		}
		start()
		if _, _, err := peer.StartSimulation(ctx, token, org.ID, q, nil); err == nil {
			t.Fatal("ignored configured capacity")
		}
		for i, instance := range []scenarios.Service{svc, peer} {
			wg.Go(func() {
				if i == 0 {
					_, results[i] = instance.Create(ctx, token, org.ID, domain.OrderTemplate, "Заказы", "")
				} else {
					_, results[i] = instance.Duplicate(ctx, token, org.ID, draft.ID, "Копия", nil)
				}
			})
		}
		wg.Wait()
		if (results[0] == nil) == (results[1] == nil) || !errors.Is(errors.Join(results...), scenarios.ErrScenarioLimit) {
			t.Fatal(results)
		}
		for i, r := range []postgres.Sessions{repo, {DB: second}} {
			wg.Go(func() {
				a := agents.Service{Repository: agentpg.Repository{Sessions: r, Now: time.Now}}
				_, results[i] = a.Save(ctx, token, org.ID, agents.Agent{Title: "Агент"})
			})
		}
		wg.Wait()
		if (results[0] == nil) == (results[1] == nil) || !errors.Is(errors.Join(results...), agents.ErrAgentLimit) {
			t.Fatal(results)
		}
		if err := dbscope.Organization(ctx, db, org.ID, func(tx pgx.Tx) error {
			_, err := tx.Exec(ctx, `INSERT INTO testing_model_usage(organization_id,purpose,model,unit,quantity,cost_rub,reserved_until) VALUES
 ($1,'voice_preview','local','character',3,0,NULL),($1,'voice_preview','local','character',5,0,NULL),
 ($1,'voice_preview','local','character',20,NULL,now()+interval '1 minute'),
 ($1,'text_simulation','local','token',7,NULL,NULL)`, org.ID)
			return err
		}); err != nil {
			t.Fatal(err)
		}
		report, err := limits.TestingUsage(ctx, token, org.ID)
		if err != nil || report.Limits != cap || len(report.Usage) != 2 || report.Usage[0].CostRUB != nil || report.Usage[1].Quantity != 8 || report.Usage[1].CostRUB == nil || *report.Usage[1].CostRUB != "0" {
			t.Fatal(report, err)
		}
		otherReport, err := limits.TestingUsage(ctx, otherToken, other.ID)
		if err != nil || len(otherReport.Usage) != 0 || otherReport.Limits != (agents.TestingLimits{Agents: 20, Scenarios: 100, Simulations: 5}) {
			t.Fatal(otherReport, err)
		}
	})
}
