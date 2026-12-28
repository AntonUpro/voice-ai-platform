package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	platformv1 "github.com/AntonUpro/voice-ai-platform/proto/gen/go/platform/v1"
	"github.com/grpc-ecosystem/grpc-gateway/v2/runtime"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	if err := run(logger); err != nil {
		logger.Error("API gateway stopped", "error", err)
		os.Exit(1)
	}
}

func run(logger *slog.Logger) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	serviceAddress := env("SYSTEM_SERVICE_ADDR", "localhost:9000")
	mux := runtime.NewServeMux()
	if err := platformv1.RegisterSystemServiceHandlerFromEndpoint(
		ctx,
		mux,
		serviceAddress,
		[]grpc.DialOption{grpc.WithTransportCredentials(insecure.NewCredentials())},
	); err != nil {
		return err
	}

	conn, err := grpc.NewClient(serviceAddress, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return err
	}
	defer conn.Close()
	healthClient := healthpb.NewHealthClient(conn)
	systemClient := platformv1.NewSystemServiceClient(conn)

	root := http.NewServeMux()
	root.Handle("/api/", mux)
	root.HandleFunc("GET /health/live", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})
	root.HandleFunc("GET /health/ready", func(w http.ResponseWriter, r *http.Request) {
		checkCtx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		response, err := healthClient.Check(checkCtx, &healthpb.HealthCheckRequest{Service: "platform.v1.SystemService"})
		_, pingErr := systemClient.Ping(checkCtx, &platformv1.PingRequest{})
		if err != nil || response.GetStatus() != healthpb.HealthCheckResponse_SERVING || pingErr != nil {
			http.Error(w, "upstream unavailable", http.StatusServiceUnavailable)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	root.HandleFunc("GET /openapi/openapi.swagger.json", func(w http.ResponseWriter, r *http.Request) {
		http.ServeFile(w, r, env("OPENAPI_FILE", "api/openapi/openapi.swagger.json"))
	})

	server := &http.Server{
		Addr:              ":" + env("GATEWAY_PORT", "8080"),
		Handler:           withCORS(root),
		ReadHeaderTimeout: 5 * time.Second,
	}
	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = server.Shutdown(shutdownCtx)
	}()

	logger.Info("HTTP gateway listening", "address", server.Addr, "upstream", serviceAddress)
	if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

func withCORS(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization, X-Request-Id")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func env(key, fallback string) string {
	if value := strings.TrimSpace(os.Getenv(key)); value != "" {
		return value
	}
	return fallback
}
