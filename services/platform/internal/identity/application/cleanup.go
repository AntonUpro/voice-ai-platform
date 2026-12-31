package application

import (
	"context"
	"log/slog"
	"time"
)

type CleanupRepository interface {
	// QueueDeletion locks one due organization and ends ownership in the same transaction.
	QueueDeletion(ctx context.Context, cutoff, now time.Time) (bool, error)
}

type Cleanup struct {
	Repository CleanupRepository
	Now        func() time.Time
}

func (c Cleanup) Process(ctx context.Context) (bool, error) {
	now := c.Now()
	return c.Repository.QueueDeletion(ctx, now.Add(-DeletionPeriod), now)
}

func (c Cleanup) Run(ctx context.Context, logger *slog.Logger) {
	for ctx.Err() == nil {
		found, err := c.Process(ctx)
		if err != nil && ctx.Err() == nil {
			logger.Error("organization cleanup queue unavailable")
		}
		if found && err == nil {
			continue
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(time.Minute):
		}
	}
}
