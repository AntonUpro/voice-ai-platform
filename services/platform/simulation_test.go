package main

import (
	"context"
	"errors"
	"os"
	"sync"
	"testing"
	"time"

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
	db, err := pgxpool.New(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	repo := postgres.Sessions{DB: db}
	sessions := identity.Sessions{Repository: repo, Now: time.Now}
	svc := scenarios.Service{Repository: scenariopg.Repository{Sessions: repo, Now: time.Now}}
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
}
