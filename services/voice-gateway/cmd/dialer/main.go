// Command dialer serves a single local Asterisk call at a time.
package main

import (
	"context"
	"log/slog"
	"net"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/AntonUpro/voice-ai-platform/services/voice-gateway/internal/audiosocket"
	"github.com/AntonUpro/voice-ai-platform/services/voice-gateway/internal/llm"
	"github.com/AntonUpro/voice-ai-platform/services/voice-gateway/internal/session"
	"github.com/AntonUpro/voice-ai-platform/services/voice-gateway/internal/speech"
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
	if err := audiosocket.ServeLocalDialer(ctx, listener, s); err != nil {
		slog.Error("serve", "error", err)
		os.Exit(1)
	}
}
