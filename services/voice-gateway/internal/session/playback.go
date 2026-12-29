package session

import (
	"bytes"
	"context"
	"errors"
	"sync"
)

var ErrOverflow = errors.New("playback queue full")

type playback struct {
	cancel context.CancelFunc
	done   <-chan error
}

// Each response has its own queue. After the writer stops, even a late
// callback from a cancelled synthesizer cannot reach the next response.
func (s Session) play(parent context.Context, tasks *sync.WaitGroup, m Media, text string) playback {
	ctx, cancel := context.WithTimeout(parent, playbackLimit)
	ctx, abort := context.WithCancelCause(ctx)
	frames := make(chan []byte, 10)
	done := make(chan error, 1)
	tasks.Go(func() {
		err := s.Speak(ctx, text, func(b []byte) error {
			if err := ctx.Err(); err != nil {
				return err
			}
			select {
			case frames <- bytes.Clone(b):
				return nil
			default:
				abort(ErrOverflow)
				return ErrOverflow
			}
		})
		if err != nil {
			abort(err)
		}
		close(frames)
	})
	tasks.Go(func() {
		defer cancel()
		err := writeFrames(ctx, m, frames)
		if cause := context.Cause(ctx); cause != nil {
			err = cause
		}
		done <- err
	})
	return playback{cancel, done}
}

func writeFrames(ctx context.Context, m Media, frames <-chan []byte) error {
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case b, ok := <-frames:
			if !ok {
				if err := ctx.Err(); err != nil {
					return err
				}
				return m.Drain(ctx)
			}
			if err := ctx.Err(); err != nil {
				return err
			}
			if err := m.Write(ctx, b); err != nil {
				return err
			}
		}
	}
}

func (p playback) interrupt(ctx context.Context, m Media) error {
	p.cancel()
	if err := <-p.done; err != nil && !errors.Is(err, context.Canceled) {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, clearLimit)
	defer cancel()
	return m.Clear(ctx)
}
