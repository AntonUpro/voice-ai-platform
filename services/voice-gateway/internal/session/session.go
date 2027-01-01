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

// Turn records what the agent attempted to say or a final caller transcript.
// Agent text does not imply the subscriber heard the entire reply.
type Turn struct {
	Agent bool
	Text  string
}

// History is scoped to one admitted connection. Finish runs after Run.
type History interface {
	Append(Turn) error
	Finish(Result, error) error
}

// Admission binds one connection to its own scenario and transcript.
type Admission struct {
	History
	Scenario *dialogue.Scenario
}

// Listen and Speak own their streams until return and honor cancellation.
// Speak sends fixed-duration frames. Classify is optional.
type Session struct {
	// A nil Scenario selects the built-in order confirmation.
	Scenario *dialogue.Scenario
	// OnTurn must not block media processing.
	OnTurn func(Turn) error
	// OnQuestion optionally signals that a question finished playing.
	OnQuestion func()
	// SilenceTimer optionally supplies the next timeout for simulated media.
	SilenceTimer func() <-chan time.Time
	// Called synchronously after a successful local stop and before the next response.
	OnInterrupt  func(time.Duration)
	OnFinal      func(time.Time)
	ModelTimeout time.Duration // Zero uses the realtime default.
	Listen       func(context.Context, Read, Report) error
	Speak        func(context.Context, string, Send) error
	Classify     func(context.Context, dialogue.Question, string) (dialogue.Intent, error)
}

type Result struct {
	BusinessResult *dialogue.Result
	Node           string
	Outcome        dialogue.Outcome
	Intent         dialogue.Intent
	ModelFailed    bool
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
	if s.SilenceTimer == nil {
		s.SilenceTimer = func() <-chan time.Time { return time.After(silenceLimit) }
	}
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

	record := func(t Turn) error {
		if s.OnTurn != nil {
			return s.OnTurn(t)
		}
		return nil
	}
	var step dialogue.Step
	if s.Scenario == nil {
		step = dialogue.Start()
	} else {
		step = s.Scenario.Start()
	}
	if !step.Hybrid() {
		s.Classify = nil
	}
	result.Intent, result.Node, result.Outcome = step.Intent, step.NodeID(), step.Outcome
	result.BusinessResult = step.Result
	if err := record(Turn{Agent: true, Text: step.Text}); err != nil {
		return result, err
	}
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
			next, ok := step.Silence()
			if !ok {
				return result, ErrSilence
			}
			silence = nil
			step = next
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
			silence = s.SilenceTimer()
			continue
		case event := <-speech:
			if event.ID <= last || step.Done() {
				continue
			}
			received := time.Now()
			// New speech supersedes an unfinished model request.
			if pending.done != nil {
				pending.cancel()
				pending = inference{}
				silence = s.SilenceTimer()
			}
			if active.done != nil {
				if err := active.interrupt(ctx, m); err != nil {
					return result, err
				}
				if s.OnInterrupt != nil {
					s.OnInterrupt(time.Since(received))
				}
				active = playback{}
				silence = s.SilenceTimer()
			}
			if !event.Final {
				continue
			}
			if s.OnFinal != nil {
				s.OnFinal(received)
			}
			if err := record(Turn{Text: event.Text}); err != nil {
				return result, err
			}
			last = event.ID
			silence = nil
			pending = s.predict(ctx, &tasks, step, event.Text)
			continue
		case p := <-pending.done:
			pending = inference{}
			result.ModelFailed = result.ModelFailed || p.failed
			step = step.Advance(p.intent)
		}
		result.Intent, result.Node, result.Outcome = step.Intent, step.NodeID(), step.Outcome
		result.BusinessResult = step.Result
		if err := record(Turn{Agent: true, Text: step.Text}); err != nil {
			return result, err
		}
		active = s.play(ctx, &tasks, m, step.Text)
	}
}
