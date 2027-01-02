package application

import (
	"context"
	"log/slog"
	"time"
)

type CleanupRepository interface {
	DeleteExpired(context.Context, time.Time) (bool, error)
}

type Cleanup struct {
	Repository CleanupRepository
	Now        func() time.Time
}

func (c Cleanup) Process(ctx context.Context) (bool, error) {
	return c.Repository.DeleteExpired(ctx, c.Now().Add(-SimulationIdleTimeout))
}

func (c Cleanup) Run(ctx context.Context, logger *slog.Logger) {
	for ctx.Err() == nil {
		found, err := c.Process(ctx)
		if err != nil && ctx.Err() == nil {
			logger.Error("simulation cleanup unavailable")
		}
		if err == nil && found {
			continue
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(time.Minute):
		}
	}
}
