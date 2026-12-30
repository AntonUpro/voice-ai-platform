package session

import (
	"context"
	"sync"

	"github.com/AntonUpro/voice-ai-platform/internal/dialogue"
)

type prediction struct {
	intent dialogue.Intent
	failed bool
}

type inference struct {
	done   <-chan prediction
	cancel context.CancelFunc
}

// Keep exact answers offline. A model failure leads to clarification.
func (s Session) predict(ctx context.Context, tasks *sync.WaitGroup, step dialogue.Step, text string) inference {
	out := make(chan prediction, 1)
	intent := dialogue.Parse(text)
	if intent != dialogue.Unknown || s.Classify == nil {
		out <- prediction{intent: intent}
		return inference{out, func() {}}
	}
	question := step.Question()
	limit := s.ModelTimeout
	if limit <= 0 {
		limit = modelLimit
	}
	ctx, cancel := context.WithTimeout(ctx, limit)
	tasks.Go(func() {
		defer cancel()
		intent, err := s.Classify(ctx, question, text)
		if err != nil || ctx.Err() != nil || !question.Allows(intent) {
			out <- prediction{dialogue.Unknown, true}
			return
		}
		out <- prediction{intent: intent}
	})
	return inference{out, cancel}
}
