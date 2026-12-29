// The development server exposes only the text simulator.
package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/AntonUpro/voice-ai-platform/services/voice-gateway/internal/llm"
)

func main() {
	if err := run(); err != nil {
		slog.Error("voice gateway stopped", "error", err)
		os.Exit(1)
	}
}

func run() error {
	var model classifier
	if name := os.Getenv("VOICE_MODEL"); name != "" {
		client, err := llm.New(os.Getenv("VOICE_MODEL_URL"), name)
		if err != nil {
			return err
		}
		model = client.Classify
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	port := os.Getenv("VOICE_PORT")
	if port == "" {
		port = "18090"
	}
	srv := &http.Server{
		Addr: "127.0.0.1:" + port, Handler: routes(model),
		ReadTimeout: 5 * time.Second, WriteTimeout: 55 * time.Second, IdleTimeout: 30 * time.Second,
	}
	stopped := make(chan error, 1)
	go func() { stopped <- srv.ListenAndServe() }()
	select {
	case err := <-stopped:
		return err
	case <-ctx.Done():
		shutdown, cancel := context.WithTimeout(context.Background(), 50*time.Second)
		defer cancel()
		if err := srv.Shutdown(shutdown); err != nil {
			return errors.Join(err, srv.Close())
		}
		return nil
	}
}
