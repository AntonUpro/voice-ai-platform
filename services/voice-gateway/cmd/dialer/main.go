// Command dialer serves a single local Asterisk call at a time.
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

	"github.com/AntonUpro/voice-ai-platform/services/voice-gateway/internal/audiosocket"
	"github.com/AntonUpro/voice-ai-platform/services/voice-gateway/internal/llm"
	"github.com/AntonUpro/voice-ai-platform/services/voice-gateway/internal/platform"
	"github.com/AntonUpro/voice-ai-platform/services/voice-gateway/internal/session"
	"github.com/AntonUpro/voice-ai-platform/services/voice-gateway/internal/speech"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	listener, err := net.Listen("tcp4", "127.0.0.1:9092")
	if err != nil {
		slog.Error("listen", "error", err)
		os.Exit(1)
	}

	client := speech.New("http://speech:8000")
	s := session.Session{Listen: client.Listen, Speak: client.Speak, Classify: llm.Compose().Classify, ModelTimeout: 20 * time.Second}
	if err := serve(ctx, listener, s); err != nil {
		slog.Error("serve", "error", err)
		os.Exit(1)
	}
}

func serve(ctx context.Context, listener net.Listener, s session.Session) error {
	addr, org, token := os.Getenv("VOICE_PLATFORM_ADDR"), os.Getenv("VOICE_ORGANIZATION_ID"), os.Getenv("VOICE_SERVICE_TOKEN")
	if addr == "" && org == "" && token == "" {
		return audiosocket.ServeLocalDialer(ctx, listener, s)
	}
	if addr == "" || org == "" || token == "" {
		return errors.New("platform requires VOICE_PLATFORM_ADDR, VOICE_ORGANIZATION_ID and VOICE_SERVICE_TOKEN")
	}
	conn, err := grpc.NewClient(addr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return err
	}
	defer conn.Close()
	client := platform.New(conn, org, token, slog.New(slog.NewJSONHandler(os.Stdout, nil)))
	return audiosocket.Serve(ctx, listener, s, client.Open)
}
