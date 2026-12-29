// Package session runs one conversation per connection.
package session

import (
	"context"
	"errors"
	"io"
	"sync"
	"time"

	"github.com/AntonUpro/voice-ai-platform/internal/dialogue"
)

// Media permits one reader and one writer concurrently. Operations must
// unblock on cancellation. Drain waits for playback, not just transmission.
type Media interface {
	Read(context.Context) ([]byte, error)
	Write(context.Context, []byte) error
	Drain(context.Context) error
	Clear(context.Context) error
	Close() error
}

type Read func(context.Context) ([]byte, error)
type Send func([]byte) error
type Report func(Speech) error

// ID increases for each utterance, starting at 1. Partials share its ID.
type Speech struct {
	ID    uint64
	Text  string
	Final bool
}

// Listen and Speak own their streams until return and honor cancellation.
// Speak sends fixed-duration frames. Classify is optional.
type Session struct {
	// OnQuestion optionally signals that a question finished playing.
	OnQuestion   func()
	ModelTimeout time.Duration // Zero uses the realtime default.
	Listen       func(context.Context, Read, Report) error
	Speak        func(context.Context, string, Send) error
	Classify     func(context.Context, string) (dialogue.Intent, error)
}

type Result struct {
	Intent      dialogue.Intent
	ModelFailed bool
}

var (
	ErrDisconnected = errors.New("media disconnected")
	ErrSilence      = errors.New("no final utterance")
)

const (
	silenceLimit  = 15 * time.Second
	playbackLimit = 10 * time.Second
	clearLimit    = time.Second
	modelLimit    = 3 * time.Second
)

// Run owns media. Only this loop advances the script and changes the active response.
func (s Session) Run(parent context.Context, m Media) (result Result, err error) {
	ctx, cancel := context.WithCancel(parent)
	var tasks sync.WaitGroup
	defer func() {
		cancel()
		err = errors.Join(err, m.Close())
		tasks.Wait()
	}()
	speech := make(chan Speech)
	stopped := make(chan error, 1)
	tasks.Go(func() {
		stopped <- s.Listen(ctx, m.Read, func(event Speech) error {
			select {
			case speech <- event:
				return nil
			case <-ctx.Done():
				return ctx.Err()
			}
		})
	})

	step := dialogue.Start()
	active := s.play(ctx, &tasks, m, step.Text)
	var last uint64
	var silence <-chan time.Time
	var pending inference
	for {
		select {
		case <-ctx.Done():
			return result, ctx.Err()
		case cause := <-stopped:
			if ctx.Err() != nil {
				return result, ctx.Err()
			}
			if cause == nil || errors.Is(cause, io.EOF) {
				cause = ErrDisconnected
			}
			return result, cause
		case <-silence:
			return result, ErrSilence
		case err := <-active.done:
			if err != nil {
				return result, err
			}
			if step.Done() {
				return result, nil
			}
			if s.OnQuestion != nil {
				s.OnQuestion()
			}
			active = playback{}
			silence = time.After(silenceLimit)
		case event := <-speech:
			if event.ID <= last || step.Done() {
				continue
			}
			// New speech supersedes an unfinished model request.
			if pending.done != nil {
				pending.cancel()
				pending = inference{}
				silence = time.After(silenceLimit)
			}
			if active.done != nil {
				if err := active.interrupt(ctx, m); err != nil {
					return result, err
				}
				active = playback{}
				silence = time.After(silenceLimit)
			}
			if !event.Final {
				continue
			}
			last = event.ID
			silence = nil
			pending = s.predict(ctx, &tasks, event.Text)
		case p := <-pending.done:
			pending = inference{}
			result.ModelFailed = result.ModelFailed || p.failed
			step = step.Advance(p.intent)
			result.Intent = step.Intent
			active = s.play(ctx, &tasks, m, step.Text)
		}
	}
}
