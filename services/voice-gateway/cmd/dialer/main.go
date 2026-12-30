// Command dialer serves local Asterisk calls.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"github.com/AntonUpro/voice-ai-platform/internal/organization"
	"github.com/AntonUpro/voice-ai-platform/services/voice-gateway/internal/audiosocket"
	"github.com/AntonUpro/voice-ai-platform/services/voice-gateway/internal/llm"
	"github.com/AntonUpro/voice-ai-platform/services/voice-gateway/internal/platform"
	"github.com/AntonUpro/voice-ai-platform/services/voice-gateway/internal/session"
	"github.com/AntonUpro/voice-ai-platform/services/voice-gateway/internal/speech"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

func main() {
	if err := run(); err != nil {
		slog.Error("dialer", "error", err)
		os.Exit(1)
	}
}

func run() error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	server := new(audiosocket.Server)
	if raw := os.Getenv("VOICE_MAX_CALLS"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 || n > 100 {
			return errors.New("VOICE_MAX_CALLS must be 1..100")
		}
		server.Limit = n
	}
	listener, err := net.Listen("tcp4", "127.0.0.1:9092")
	if err != nil {
		return err
	}

	defer listener.Close()
	admin, err := net.Listen("tcp4", "127.0.0.1:9093")
	if err != nil {
		return err
	}
	httpServer := &http.Server{Handler: monitor(server), ReadHeaderTimeout: 2 * time.Second, WriteTimeout: 2 * time.Second}
	done := make(chan error, 1)
	go func() {
		err := httpServer.Serve(admin)
		if errors.Is(err, http.ErrServerClosed) {
			err = nil
		}
		done <- err
		stop()
	}()
	speechURL := os.Getenv("VOICE_SPEECH_URL")
	if speechURL == "" {
		speechURL = "http://speech:8000"
	}
	client := speech.New(speechURL)
	s := session.Session{Listen: client.Listen, Speak: client.Speak, Classify: llm.Compose().Classify, ModelTimeout: 20 * time.Second}
	err = serve(ctx, listener, s, server)
	return errors.Join(err, httpServer.Close(), <-done)
}

func monitor(s *audiosocket.Server) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health/ready", func(w http.ResponseWriter, _ *http.Request) {
		if !s.Ready() {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		w.WriteHeader(http.StatusOK)
	})
	mux.HandleFunc("GET /metrics", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(s.Snapshot())
	})
	return mux
}

func serve(ctx context.Context, listener net.Listener, s session.Session, server *audiosocket.Server) error {
	addr, org, token := os.Getenv("VOICE_PLATFORM_ADDR"), os.Getenv("VOICE_ORGANIZATION_ID"), os.Getenv("VOICE_SERVICE_TOKEN")
	if addr == "" && org == "" && token == "" {
		return server.ServeLocalDialer(ctx, listener, s)
	}
	if addr == "" || !organization.ValidID(org) || token == "" {
		return errors.New("platform requires VOICE_PLATFORM_ADDR, a canonical UUID in VOICE_ORGANIZATION_ID and VOICE_SERVICE_TOKEN")
	}
	conn, err := grpc.NewClient(addr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return err
	}
	defer conn.Close()
	client := platform.New(conn, org, token, slog.New(slog.NewJSONHandler(os.Stdout, nil)))
	return server.Serve(ctx, listener, s, client.Open)
}
