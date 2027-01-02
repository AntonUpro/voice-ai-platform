package main

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/url"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/AntonUpro/voice-ai-platform/internal/llm"
	"github.com/AntonUpro/voice-ai-platform/internal/organization"
	platformv1 "github.com/AntonUpro/voice-ai-platform/proto/gen/go/platform/v1"
	agents "github.com/AntonUpro/voice-ai-platform/services/platform/internal/agents/application"
	agentpg "github.com/AntonUpro/voice-ai-platform/services/platform/internal/agents/repository/postgres"
	"github.com/AntonUpro/voice-ai-platform/services/platform/internal/agents/silero"
	agentgrpc "github.com/AntonUpro/voice-ai-platform/services/platform/internal/agents/transport/grpc"
	"github.com/AntonUpro/voice-ai-platform/services/platform/internal/dbscope"
	identity "github.com/AntonUpro/voice-ai-platform/services/platform/internal/identity/application"
	"github.com/AntonUpro/voice-ai-platform/services/platform/internal/identity/domain"
	identitypg "github.com/AntonUpro/voice-ai-platform/services/platform/internal/identity/repository/postgres"
	identitygrpc "github.com/AntonUpro/voice-ai-platform/services/platform/internal/identity/transport/grpc"
	mail "github.com/AntonUpro/voice-ai-platform/services/platform/internal/mail/application"
	maildb "github.com/AntonUpro/voice-ai-platform/services/platform/internal/mail/repository/postgres"
	mailsmtp "github.com/AntonUpro/voice-ai-platform/services/platform/internal/mail/smtp"
	scenarios "github.com/AntonUpro/voice-ai-platform/services/platform/internal/scenarios/application"
	scenariopg "github.com/AntonUpro/voice-ai-platform/services/platform/internal/scenarios/repository/postgres"
	scenariogrpc "github.com/AntonUpro/voice-ai-platform/services/platform/internal/scenarios/transport/grpc"
	voice "github.com/AntonUpro/voice-ai-platform/services/platform/internal/voice/application"
	voicepg "github.com/AntonUpro/voice-ai-platform/services/platform/internal/voice/repository/postgres"
	voicegrpc "github.com/AntonUpro/voice-ai-platform/services/platform/internal/voice/transport/grpc"
	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/grpc"
	"google.golang.org/grpc/health"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/reflection"
)

const serviceName = "platform"

type systemServer struct {
	platformv1.UnimplementedSystemServiceServer
	db *pgxpool.Pool
}

func (s *systemServer) Ping(ctx context.Context, _ *platformv1.PingRequest) (*platformv1.PingResponse, error) {
	if err := s.db.Ping(ctx); err != nil {
		return nil, err
	}

	return &platformv1.PingResponse{Status: "ok", Service: serviceName}, nil
}

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	if err := run(logger); err != nil {
		logger.Error("platform service stopped", "error", err)
		os.Exit(1)
	}
}

func run(logger *slog.Logger) error {
	databaseURL := env("DATABASE_URL", "postgres://voice_app:voice_app_dev@localhost:5432/voice_ai?sslmode=disable")
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	db, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		return err
	}
	defer db.Close()

	connectCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	if err := dbscope.Check(connectCtx, db); err != nil {
		return errors.New("connect to PostgreSQL: " + err.Error())
	}

	outbox := maildb.New(db)
	queue, err := mailQueue(outbox)
	if err != nil {
		return err
	}
	if err := outbox.Check(connectCtx); err != nil {
		return err
	}

	registrations := identitypg.Registrations{DB: db}
	if err := registrations.Check(connectCtx); err != nil {
		return err
	}
	registration, err := registrationService(registrations, queue)
	if err != nil {
		return err
	}

	limit, err := strconv.Atoi(env("LOGIN_FAILURE_LIMIT", "10"))
	if err != nil || limit < 1 {
		return errors.New("invalid LOGIN_FAILURE_LIMIT")
	}
	window, err := time.ParseDuration(env("LOGIN_FAILURE_WINDOW", "15m"))
	if err != nil || window <= 0 {
		return errors.New("invalid LOGIN_FAILURE_WINDOW")
	}
	sessionRepo := identitypg.Sessions{DB: db}
	if err := sessionRepo.Check(connectCtx); err != nil {
		return err
	}
	classifier := llm.Compose()
	if base := env("VOICE_MODEL_URL", "http://127.0.0.1:18091"); base != "http://llm:8080" {
		client, err := llm.New(base, "rusmind")
		if err != nil {
			return err
		}
		classifier = client
	}
	models, err := loadCatalog(os.Getenv("MODEL_CATALOG_FILE"), env("VOICE_SAMPLE_DIR", "local-models/.cache/samples"))
	if err != nil {
		return err
	}
	scenarioRepo := scenariopg.Repository{Sessions: sessionRepo, Now: time.Now}
	if err := scenarioRepo.Check(connectCtx); err != nil {
		return err
	}
	agentRepo := agentpg.Repository{Sessions: sessionRepo, Now: time.Now}
	if err := agentRepo.Check(connectCtx); err != nil {
		return err
	}
	sessions := &identity.Sessions{Repository: sessionRepo, Now: time.Now, Limit: limit, Window: window}

	dailyLimit, err := strconv.Atoi(env("INVITATION_DAILY_LIMIT", "50"))
	if err != nil || dailyLimit < 1 {
		return errors.New("invalid INVITATION_DAILY_LIMIT")
	}
	staff := &identity.Staff{Sessions: sessions, Queue: queue, Origin: registration.Origin, DailyLimit: dailyLimit}

	resetLimit, err := strconv.Atoi(env("PASSWORD_RESET_HOURLY_LIMIT", "5"))
	if err != nil || resetLimit < 1 {
		return errors.New("invalid PASSWORD_RESET_HOURLY_LIMIT")
	}
	passwords := &identity.Passwords{
		Repository: sessionRepo, Sessions: sessions, Queue: queue,
		Origin: registration.Origin, Blocklist: registration.Blocklist,
		HourlyLimit: resetLimit, Now: time.Now,
	}

	address := ":" + env("PLATFORM_GRPC_PORT", "9000")
	listener, err := net.Listen("tcp", address)
	if err != nil {
		return err
	}

	grpcServer := grpc.NewServer()
	platformv1.RegisterScenarioServiceServer(grpcServer, &scenariogrpc.Server{Service: scenarios.Service{Repository: scenarioRepo, Models: models, Classify: classifier.ClassifySimulation}})
	platformv1.RegisterAgentServiceServer(grpcServer, &agentgrpc.Server{Service: agents.Service{Repository: agentRepo, Models: models, Synthesizer: silero.Client{URL: env("SPEECH_URL", "http://127.0.0.1:18089")}}})
	platformv1.RegisterIdentityServiceServer(grpcServer, &identitygrpc.Server{Registration: registration, Sessions: sessions, Passwords: passwords, Staff: staff})
	platformv1.RegisterSystemServiceServer(grpcServer, &systemServer{db: db})
	org, token := os.Getenv("VOICE_ORGANIZATION_ID"), os.Getenv("VOICE_SERVICE_TOKEN")
	if org != "" || token != "" {
		if !organization.ValidID(org) || token == "" {
			return errors.New("voice RPC requires a canonical UUID in VOICE_ORGANIZATION_ID and VOICE_SERVICE_TOKEN")
		}
		platformv1.RegisterVoiceServiceServer(grpcServer, voicegrpc.New(voice.New(voicepg.New(db), org, token)))
	}
	healthServer := health.NewServer()
	healthServer.SetServingStatus("", healthpb.HealthCheckResponse_SERVING)
	healthServer.SetServingStatus("platform.v1.SystemService", healthpb.HealthCheckResponse_SERVING)
	healthpb.RegisterHealthServer(grpcServer, healthServer)
	reflection.Register(grpcServer)

	simulationDone := make(chan struct{})
	go func() {
		defer close(simulationDone)
		scenarios.Cleanup{Repository: scenarioRepo, Now: time.Now}.Run(ctx, logger)
	}()
	cleanupDone := make(chan struct{})
	go func() {
		defer close(cleanupDone)
		identity.Cleanup{Repository: sessionRepo, Now: time.Now}.Run(ctx, logger)
	}()
	mailDone := make(chan struct{})
	go func() {
		defer close(mailDone)
		queue.Run(ctx, logger)
	}()
	defer func() {
		stop()
		<-mailDone
		<-cleanupDone
		<-simulationDone
	}()

	go func() {
		<-ctx.Done()
		grpcServer.GracefulStop()
	}()

	logger.Info("platform gRPC service listening", "address", address)
	if err := grpcServer.Serve(listener); err != nil && !errors.Is(err, grpc.ErrServerStopped) {
		return err
	}
	return nil
}

func env(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

func mailQueue(outbox *maildb.Outbox) (*mail.Queue, error) {
	interval, err := time.ParseDuration(env("MAIL_RESEND_INTERVAL", "1m"))
	if err != nil || interval < time.Microsecond {
		return nil, errors.New("invalid MAIL_RESEND_INTERVAL")
	}
	startTLS, err := strconv.ParseBool(env("SMTP_STARTTLS", "true"))
	if err != nil {
		return nil, errors.New("invalid SMTP_STARTTLS")
	}
	sender := mailsmtp.Sender{
		Address:  env("SMTP_ADDR", "localhost:1025"),
		From:     env("SMTP_FROM", "noreply@example.invalid"),
		StartTLS: startTLS,
		Username: os.Getenv("SMTP_USERNAME"),
		Password: os.Getenv("SMTP_PASSWORD"),
	}
	if err := sender.Validate(); err != nil {
		return nil, err
	}
	return mail.New(outbox, sender, interval, time.Now), nil
}

func registrationService(repo identity.RegistrationRepository, queue *mail.Queue) (*identity.Registration, error) {
	limit, err := strconv.Atoi(env("REGISTRATION_HOURLY_LIMIT", "10"))
	if err != nil || limit < 1 {
		return nil, errors.New("invalid REGISTRATION_HOURLY_LIMIT")
	}
	origin, err := url.Parse(env("WEB_ORIGIN", "http://localhost:5173"))
	if err != nil || (origin.Scheme != "http" && origin.Scheme != "https") || origin.Hostname() == "" || origin.User != nil ||
		(origin.Path != "" && origin.Path != "/") || origin.RawQuery != "" || origin.Fragment != "" || origin.ForceQuery {
		return nil, errors.New("invalid WEB_ORIGIN")
	}
	var extra io.Reader = strings.NewReader("")
	if path := os.Getenv("PASSWORD_BLOCKLIST_FILE"); path != "" {
		f, err := os.Open(path)
		if err != nil {
			return nil, err
		}
		defer f.Close()
		extra = f
	}
	list, err := domain.ReadBlocklist(extra)
	if err != nil {
		return nil, err
	}
	return &identity.Registration{
		Repository: repo, Queue: queue,
		HourlyLimit: limit, Origin: origin.Scheme + "://" + origin.Host,
		Blocklist: list, Now: time.Now,
	}, nil
}
