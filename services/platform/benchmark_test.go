package main

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"fmt"
	"net/netip"
	"os"
	"runtime"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"github.com/AntonUpro/voice-ai-platform/internal/dialogue"
	pb "github.com/AntonUpro/voice-ai-platform/proto/gen/go/platform/v1"
	agents "github.com/AntonUpro/voice-ai-platform/services/platform/internal/agents/application"
	agentdomain "github.com/AntonUpro/voice-ai-platform/services/platform/internal/agents/domain"
	agentpg "github.com/AntonUpro/voice-ai-platform/services/platform/internal/agents/repository/postgres"
	"github.com/AntonUpro/voice-ai-platform/services/platform/internal/dbscope"
	identity "github.com/AntonUpro/voice-ai-platform/services/platform/internal/identity/application"
	"github.com/AntonUpro/voice-ai-platform/services/platform/internal/identity/repository/postgres"
	mail "github.com/AntonUpro/voice-ai-platform/services/platform/internal/mail/application"
	"github.com/AntonUpro/voice-ai-platform/services/platform/internal/mail/domain"
	maildb "github.com/AntonUpro/voice-ai-platform/services/platform/internal/mail/repository/postgres"
	scenarios "github.com/AntonUpro/voice-ai-platform/services/platform/internal/scenarios/application"
	scenariopg "github.com/AntonUpro/voice-ai-platform/services/platform/internal/scenarios/repository/postgres"
	voice "github.com/AntonUpro/voice-ai-platform/services/platform/internal/voice/application"
	voicepg "github.com/AntonUpro/voice-ai-platform/services/platform/internal/voice/repository/postgres"
	voicegrpc "github.com/AntonUpro/voice-ai-platform/services/platform/internal/voice/transport/grpc"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/grpc/metadata"
)

type queryCounter struct{ atomic.Uint64 }

func (q *queryCounter) TraceQueryStart(ctx context.Context, _ *pgx.Conn, _ pgx.TraceQueryStartData) context.Context {
	q.Add(1)
	return ctx
}

func (*queryCounter) TraceQueryEnd(context.Context, *pgx.Conn, pgx.TraceQueryEndData) {}

type operation func() error

// Measure PostgreSQL independently of inference latency.
type benchmarkSynthesizer struct{}

func (benchmarkSynthesizer) Supports(string, string, string) bool { return true }
func (benchmarkSynthesizer) Synthesize(context.Context, agentdomain.Speech, string) ([]byte, error) {
	return []byte("audio"), nil
}

// Run against disposable fixtures only. Each worker owns a separate voice session.
func BenchmarkPostgres(b *testing.B) {
	url := os.Getenv("PLATFORM_BENCH_DATABASE_URL")
	if url == "" {
		b.Skip("use services/platform/testdata/baseline.sh")
	}
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		b.Fatal(err)
	}
	var queries queryCounter
	cfg.ConnConfig.Tracer = &queries
	cfg.MaxConns = int32(runtime.GOMAXPROCS(0))
	ctx := metadata.NewIncomingContext(b.Context(), metadata.Pairs("authorization", "Bearer test"))
	db, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		b.Fatal(err)
	}
	defer db.Close()
	if err := dbscope.Check(ctx, db); err != nil {
		b.Fatal(err)
	}

	b.Run("Register", func(b *testing.B) {
		registration := identity.Registration{
			Repository: postgres.Registrations{DB: db}, Queue: mail.New(nil, nil, time.Minute, time.Now),
			HourlyLimit: 100000, Origin: "https://example.invalid", Now: time.Now,
		}
		measure(b, &queries, func() operation {
			var addr [16]byte
			rand.Read(addr[:])
			ip := netip.AddrFrom16(addr)
			return func() error {
				return registration.Register(ctx, ip, "Test", rand.Text()+"@example.invalid", rand.Text())
			}
		})
	})
	b.Run("RequestPasswordReset", func(b *testing.B) {
		measure(b, &queries, func() operation {
			email := rand.Text() + "@example.invalid"
			if _, err := db.Exec(ctx, "SELECT issue_verification($1,'Test','fixture',$2,now())", email, []byte(rand.Text())); err != nil {
				b.Fatal(err)
			}
			now := time.Now()
			clock := func() time.Time { return now }
			service := identity.Passwords{Repository: postgres.Sessions{DB: db}, Queue: mail.New(nil, nil, time.Minute, clock), HourlyLimit: 5, Origin: "https://example.invalid", Now: clock}
			return func() error {
				now = now.Add(time.Hour)
				return service.RequestPasswordReset(ctx, email)
			}
		})
	})
	b.Run("Organizations", func(b *testing.B) {
		repo := postgres.Sessions{DB: db}
		sessions := identity.Sessions{Repository: repo, Now: time.Now}
		staff := identity.Staff{Sessions: &sessions, Queue: mail.New(nil, nil, time.Minute, time.Now), Origin: "https://example.invalid", DailyLimit: 100000}
		for _, op := range []string{"Create", "List", "Get", "Update", "Members", "Invite", "Audit", "ListLaunchOptions", "PrepareLaunch", "StartSimulation", "SendSimulationEvent", "ListScenarioLinks", "ChangeScenarioLink", "ListScenarios", "ListScenariosSingle", "GetScenario", "CreateScenario", "UpdateScenario", "PreviewScenario", "DuplicateScenario", "SaveScenarioSource", "ArchiveScenario", "DeleteScenario", "PublishScenario", "GetScenarioVersion", "RestoreScenarioVersion", "ListAgents", "ListAgentsSingle", "GetAgent", "CreateAgent", "UpdateAgent", "ArchiveAgent", "DeleteAgent", "PublishAgent", "GetAgentVersion", "RestoreAgentVersion", "Catalog", "VoiceSample", "PreviewVoice"} {
			b.Run(op, func(b *testing.B) {
				measure(b, &queries, func() operation {
					token := signedInUser(b, ctx, db, repo)
					o, err := sessions.CreateOrganization(ctx, token, "Shop", "")
					if err != nil {
						b.Fatal(err)
					}
					models, err := loadCatalog("", "")
					if err != nil {
						b.Fatal(err)
					}
					agentService := agents.Service{Synthesizer: benchmarkSynthesizer{}, Models: models, Repository: agentpg.Repository{Sessions: repo, Now: time.Now}}
					capacity := int32(b.N + 100)
					if err := agentService.UpdateTestingLimits(ctx, token, o.ID, agents.TestingLimits{Agents: capacity, Scenarios: capacity, Simulations: capacity}); err != nil {
						b.Fatal(err)
					}
					if op == "VoiceSample" {
						for _, m := range models {
							if m.ID == "silero-v5-6-ru" {
								m.Voices[0].WAV = make([]byte, 480000)
							}
						}
					}
					switch op {
					case "ListScenarios", "ListScenariosSingle", "GetScenario", "CreateScenario", "UpdateScenario", "PreviewScenario", "DuplicateScenario", "SaveScenarioSource", "ArchiveScenario", "DeleteScenario", "PublishScenario", "GetScenarioVersion", "RestoreScenarioVersion", "StartSimulation", "SendSimulationEvent":
						// Each iteration starts or consumes a fresh simulation.
						svc := scenarios.Service{Repository: scenariopg.Repository{Sessions: repo, Now: time.Now}}
						return scenarioOperation(b, svc, token, o.ID, op)
					}

					if op == "PrepareLaunch" || op == "ListLaunchOptions" || op == "ListScenarioLinks" || op == "ChangeScenarioLink" {
						svc := scenarios.Service{Repository: scenariopg.Repository{Sessions: repo, Now: time.Now}, Models: models}
						a, err := agentService.Save(ctx, token, o.ID, agents.Agent{Title: "Shop", Speech: &agentdomain.Speech{Language: "ru", Voice: "aidar", TTS: "silero-v5-6-ru", ASR: "whisper-small", LLM: "rusmind-4.7"}})
						if err != nil {
							b.Fatal(err)
						}
						var draft scenarios.Draft
						count := 1
						if op == "ListScenarioLinks" {
							count = 100
						}
						for range count {
							draft, err = svc.Create(ctx, token, o.ID, "order-confirmation", "Shop", "")
							if err != nil {
								b.Fatal(err)
							}
						}
						if op == "PrepareLaunch" || op == "ListLaunchOptions" {
							if err := svc.ChangeLink(ctx, token, o.ID, a.ID, draft.ID, "connect"); err != nil {
								b.Fatal(err)
							}
							if op == "ListLaunchOptions" {
								return func() error { _, err := svc.ListLaunchOptions(ctx, token, o.ID, a.ID, ""); return err }
							}
							if _, err := agentService.Publish(ctx, token, o.ID, a.ID, a.Revision, ""); err != nil {
								b.Fatal(err)
							}
							if _, err := svc.Publish(ctx, token, o.ID, draft.ID, draft.Revision, ""); err != nil {
								b.Fatal(err)
							}
							return func() error {
								_, err := svc.PrepareLaunch(ctx, token, o.ID, scenarios.Selection{AgentID: a.ID, ScenarioID: draft.ID, AgentVersion: 1, ScenarioVersion: 1})
								return err
							}
						}
						action := "connect"
						return func() error {
							if op == "ListScenarioLinks" {
								links, err := svc.ListLinks(ctx, token, o.ID, a.ID, "")
								if err == nil && len(links) != count {
									b.Fatal("missing link options")
								}
								return err
							}
							err := svc.ChangeLink(ctx, token, o.ID, a.ID, draft.ID, action)
							if action == "connect" {
								action = "disconnect"
							} else {
								action = "connect"
							}
							return err
						}
					}
					if op == "ArchiveAgent" || op == "DeleteAgent" || op == "PublishAgent" || op == "GetAgentVersion" || op == "RestoreAgentVersion" {
						// Include a warmup and allow any worker to take all iterations.
						// Prepare each draft and any required publication outside the timed section.
						ids := make([]string, b.N+1)
						for i := range ids {
							a, err := agentService.Save(ctx, token, o.ID, agents.Agent{Title: "Shop", Name: "Анна",
								Speech: &agentdomain.Speech{Language: "ru", Voice: "aidar", TTS: "silero-v5-6-ru", ASR: "whisper-small", LLM: "rusmind-4.7"}})
							if err != nil {
								b.Fatal(err)
							}
							if op != "PublishAgent" && op != "DeleteAgent" {
								if _, err := agentService.Publish(ctx, token, o.ID, a.ID, 1, ""); err != nil {
									b.Fatal(err)
								}
							}
							ids[i] = a.ID
						}
						return func() error {
							id := ids[0]
							ids = ids[1:]
							switch op {
							case "ArchiveAgent":
								return agentService.SetArchived(ctx, token, o.ID, id, true)
							case "DeleteAgent":
								return agentService.Delete(ctx, token, o.ID, id, 1)
							case "GetAgentVersion":
								_, err := agentService.Version(ctx, token, o.ID, id, 1)
								return err
							case "RestoreAgentVersion":
								_, err := agentService.Restore(ctx, token, o.ID, id, 1, 1)
								return err
							}
							_, err := agentService.Publish(ctx, token, o.ID, id, 1, "")
							return err
						}
					}
					var agent agents.Agent
					fixtureCount := map[string]int{"ListAgents": 20, "ListAgentsSingle": 1, "GetAgent": 1, "UpdateAgent": 1}
					for range fixtureCount[op] {
						agent, err = agentService.Save(ctx, token, o.ID, agents.Agent{Title: "Shop"})
						if err != nil {
							b.Fatal(err)
						}
					}
					return func() error {
						var err error
						switch op {
						case "PreviewVoice":
							_, err = agentService.PreviewVoice(ctx, token, o.ID, &agentdomain.Speech{Language: "ru", TTS: "silero-v5-6-ru", Voice: "aidar"}, "Заказ", "")
						case "VoiceSample":
							_, err = agentService.VoiceSample(ctx, token, o.ID, "silero-v5-6-ru", "eugene")
						case "Catalog":
							_, err = agentService.Catalog(ctx, token, o.ID)
						case "GetAgent":
							_, err = agentService.Get(ctx, token, o.ID, agent.ID)
						case "CreateAgent":
							_, err = agentService.Save(ctx, token, o.ID, agents.Agent{Title: "Shop"})
						case "UpdateAgent":
							agent, err = agentService.Save(ctx, token, o.ID, agent)
						case "ListAgents", "ListAgentsSingle":
							list, err := agentService.List(ctx, token, o.ID, false)
							if err == nil && len(list) != fixtureCount[op] {
								return errors.New("incomplete agent list")
							}
							return err
						case "Create":
							_, err = sessions.CreateOrganization(ctx, token, "Shop", "")
						case "List":
							_, err = sessions.ListOrganizations(ctx, token)
						case "Get":
							_, err = sessions.GetOrganization(ctx, token, o.ID)
						case "Audit":
							_, err = sessions.ListAuditEvents(ctx, token, o.ID, 50, "")
						case "Members":
							_, err = staff.ListMembers(ctx, token, o.ID)
						case "Invite":
							_, err = staff.CreateInvitation(ctx, token, o.ID, rand.Text()+"@example.invalid", "viewer")
						case "Update":
							name := rand.Text()
							_, err = sessions.UpdateOrganization(ctx, token, o.ID, &name, nil)
						}
						return err
					}
				})
			})
		}
	})
	b.Run("Self", func(b *testing.B) {
		profiles := postgres.NewProfileRepository(db)
		measure(b, &queries, func() operation {
			return func() error {
				p, err := identity.Self(ctx, profiles, "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa")
				if err == nil && (p.Name != "Pilot" || len(p.Memberships) != 1) {
					return errors.New("unexpected profile")
				}
				return err
			}
		})
	})
	b.Run("Append", func(b *testing.B) {
		const org = "11111111-1111-4111-8111-111111111111"
		server := voicegrpc.New(voice.New(voicepg.New(db), org, "test"))
		measure(b, &queries, func() operation {
			id := rand.Text()
			err := dbscope.Organization(ctx, db, org, func(tx pgx.Tx) error {
				_, err := tx.Exec(ctx, `INSERT INTO voice_calls
 (organization_id,call_id,admission,expires_at,scenario_version,session_id,owner_id,pinned_version,opened_at)
 VALUES ($1,$2,gen_random_uuid(),now()+interval '1 hour','order-v1',$2,'owner','order-v1',now())`, org, id)
				return err
			})
			if err != nil {
				b.Fatal(err)
			}
			req := &pb.AppendRequest{Key: &pb.SessionKey{OrganizationId: org, SessionId: id, OwnerId: "owner"},
				Speaker: pb.Speaker_SPEAKER_CALLER, Text: "да"}
			return func() error {
				req.Sequence++
				_, err := server.Append(ctx, req)
				return err
			}
		})
	})
	b.Run("Enqueue", func(b *testing.B) {
		q := mail.New(nil, nil, time.Minute, time.Now)
		measure(b, &queries, func() operation {
			prefix := rand.Text()
			var n int
			return func() error {
				n++
				msg := domain.Message{To: fmt.Sprintf("%s-%d@example.invalid", prefix, n), Subject: "Test", Body: "Test"}
				return pgx.BeginFunc(ctx, db, func(tx pgx.Tx) error {
					return q.Enqueue(ctx, maildb.InTx(tx), domain.VerifyEmail, msg)
				})
			}
		})
	})
}

// signedInUser registers a verified user and returns a live session token.
func signedInUser(tb testing.TB, ctx context.Context, db *pgxpool.Pool, repo postgres.Sessions) string {
	tb.Helper()
	email, token := rand.Text()+"@example.invalid", rand.Text()
	digest := sha256.Sum256([]byte(token))
	if _, err := db.Exec(ctx, "SELECT issue_verification($1,'Test','fixture',$2,now()+interval '1 hour')", email, digest[:]); err != nil {
		tb.Fatal(err)
	}
	if _, err := db.Exec(ctx, "SELECT verify_email($1,now())", digest[:]); err != nil {
		tb.Fatal(err)
	}
	login := identity.Login{Email: email, Digest: digest, Limit: 10, Window: time.Minute}
	if err := repo.Login(ctx, login, time.Now, func(hash string) bool { return hash == "fixture" }); err != nil {
		tb.Fatal(err)
	}
	return token
}

func measure(b *testing.B, queries *queryCounter, setup func() operation) {
	ops := make([]operation, runtime.GOMAXPROCS(0))
	for i := range ops {
		ops[i] = setup()
		if err := ops[i](); err != nil {
			b.Fatal(err)
		}
	}
	samples := make([]time.Duration, b.N)
	var worker, index atomic.Int64
	queries.Store(0)
	b.ResetTimer()
	b.RunParallel(func(pb *testing.PB) {
		op := ops[worker.Add(1)-1]
		for pb.Next() {
			start := time.Now()
			err := op()
			elapsed := time.Since(start)
			if err != nil {
				b.Error(err)
				return
			}
			samples[index.Add(1)-1] = elapsed
		}
	})
	b.StopTimer()
	if b.Failed() {
		return
	}
	slices.Sort(samples)
	for _, p := range []int{50, 95, 99} {
		b.ReportMetric(float64(samples[(p*b.N-1)/100])/1e3, fmt.Sprintf("p%d-us", p))
	}
	b.ReportMetric(float64(queries.Load())/float64(b.N), "sql/op")
	b.ReportMetric(float64(b.N)/b.Elapsed().Seconds(), "ops/s")
}

func scenarioOperation(b *testing.B, svc scenarios.Service, token, org, op string) operation {
	ctx := b.Context()
	create := func() (scenarios.Draft, error) { return svc.Create(ctx, token, org, "order-confirmation", "Shop", "") }
	if op == "CreateScenario" {
		return func() error { _, err := create(); return err }
	}
	count := 1
	if op == "ListScenarios" {
		count = 100
	}
	var draft scenarios.Draft
	for range count {
		var err error
		draft, err = create()
		if err != nil {
			b.Fatal(err)
		}
	}
	switch op {
	case "ArchiveScenario", "DeleteScenario", "PublishScenario", "GetScenarioVersion", "RestoreScenarioVersion":
		// Include a warmup and allow any worker to take all iterations.
		ids := make([]string, b.N+1)
		for i := range ids {
			d, err := create()
			if err != nil {
				b.Fatal(err)
			}
			if op != "PublishScenario" && op != "DeleteScenario" {
				if _, err := svc.Publish(ctx, token, org, d.ID, 1, ""); err != nil {
					b.Fatal(err)
				}
			}
			ids[i] = d.ID
		}
		return func() error {
			id := ids[0]
			ids = ids[1:]
			switch op {
			case "ArchiveScenario":
				return svc.SetArchived(ctx, token, org, id, true)
			case "DeleteScenario":
				return svc.Delete(ctx, token, org, id, 1)
			case "GetScenarioVersion":
				_, err := svc.Version(ctx, token, org, id, 1)
				return err
			case "RestoreScenarioVersion":
				_, err := svc.Restore(ctx, token, org, id, 1, 1)
				return err
			}
			_, err := svc.Publish(ctx, token, org, id, 1, "")
			return err
		}
	case "StartSimulation":
		q := scenarios.Selection{ScenarioID: draft.ID, TestOnly: true}
		return func() error { _, _, err := svc.StartSimulation(ctx, token, org, q, nil); return err }
	case "SendSimulationEvent":
		// Each event moves a fresh test from the question to the clarification.
		ids := make([]string, b.N+1)
		for i := range ids {
			s, _, err := svc.StartSimulation(ctx, token, org, scenarios.Selection{ScenarioID: draft.ID, TestOnly: true}, nil)
			if err != nil {
				b.Fatal(err)
			}
			ids[i] = s.ID
		}
		return func() error {
			id := ids[0]
			ids = ids[1:]
			_, err := svc.SendSimulationEvent(ctx, token, org, id, scenarios.SimulationEvent{Kind: "repeat"})
			return err
		}
	case "ListScenarios", "ListScenariosSingle":
		return func() error {
			list, err := svc.List(ctx, token, org, false)
			if err == nil && len(list.Scenarios) != count {
				return errors.New("incomplete scenario list")
			}
			return err
		}
	case "PreviewScenario":
		form, _ := draft.Form()
		texts := form.Texts()
		texts.Question = "Заказ {{order_id}}?"
		draft, err := svc.Update(ctx, token, org, scenarios.Edit{
			ID: draft.ID, Title: draft.Title, ExpectedRevision: draft.Revision, Texts: &texts,
			Variables: []dialogue.Variable{{Name: "order_id", Type: "text", Required: true}},
		})
		if err != nil {
			b.Fatal(err)
		}
		values := map[string]string{"order_id": "001452"}
		return func() error {
			preview, err := svc.Preview(ctx, token, org, scenarios.PreviewInput{ScenarioID: draft.ID, ExpectedRevision: draft.Revision, Values: values})
			if err == nil && preview.Replies["question"] != "Здравствуйте! Заказ 001452?" {
				return errors.New("invalid scenario preview")
			}
			return err
		}
	case "GetScenario":
		return func() error { _, err := svc.Get(ctx, token, org, draft.ID); return err }
	case "DuplicateScenario":
		return func() error { _, err := svc.Duplicate(ctx, token, org, draft.ID, "Copy", nil); return err }
	case "SaveScenarioSource":
		source, err := draft.Text()
		if err != nil {
			b.Fatal(err)
		}
		return func() error {
			var err error
			draft, _, err = svc.SaveSource(ctx, token, org, scenarios.SourceEdit{ID: draft.ID, ExpectedRevision: draft.Revision, Source: source})
			return err
		}
	default:
		form, _ := draft.Form()
		texts := form.Texts()
		return func() error {
			var err error
			draft, err = svc.Update(ctx, token, org, scenarios.Edit{ID: draft.ID, Title: draft.Title, ExpectedRevision: draft.Revision, Texts: &texts})
			return err
		}
	}
}
