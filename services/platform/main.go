package main

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/AntonUpro/voice-ai-platform/internal/organization"
	platformv1 "github.com/AntonUpro/voice-ai-platform/proto/gen/go/platform/v1"
	"github.com/AntonUpro/voice-ai-platform/services/platform/internal/dbscope"
	"github.com/AntonUpro/voice-ai-platform/services/platform/internal/voice"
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

	address := ":" + env("PLATFORM_GRPC_PORT", "9000")
	listener, err := net.Listen("tcp", address)
	if err != nil {
		return err
	}

	grpcServer := grpc.NewServer()
	platformv1.RegisterSystemServiceServer(grpcServer, &systemServer{db: db})
	org, token := os.Getenv("VOICE_ORGANIZATION_ID"), os.Getenv("VOICE_SERVICE_TOKEN")
	if org != "" || token != "" {
		if !organization.ValidID(org) || token == "" {
			return errors.New("voice RPC requires a canonical UUID in VOICE_ORGANIZATION_ID and VOICE_SERVICE_TOKEN")
		}
		platformv1.RegisterVoiceServiceServer(grpcServer, voice.New(db, org, token))
	}
	healthServer := health.NewServer()
	healthServer.SetServingStatus("", healthpb.HealthCheckResponse_SERVING)
	healthServer.SetServingStatus("platform.v1.SystemService", healthpb.HealthCheckResponse_SERVING)
	healthpb.RegisterHealthServer(grpcServer, healthServer)
	reflection.Register(grpcServer)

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
