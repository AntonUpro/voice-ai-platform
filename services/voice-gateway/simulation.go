package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/AntonUpro/voice-ai-platform/internal/dialogue"
	"github.com/AntonUpro/voice-ai-platform/services/voice-gateway/internal/session"
)

type classifier func(context.Context, string) (dialogue.Intent, error)

type simulation struct {
	Replies     []string        `json:"replies"`
	Intent      dialogue.Intent `json:"intent,omitempty"`
	Node        string          `json:"node,omitempty"`
	ModelFailed bool            `json:"model_failed,omitempty"`
}

func routes(model classifier) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health/ready", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
	mux.HandleFunc("POST /simulate", func(w http.ResponseWriter, r *http.Request) {
		var input struct {
			Answers   []string          `json:"answers"`
			Scenario  json.RawMessage   `json:"scenario"`
			Variables map[string]string `json:"variables"`
		}
		d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10))
		d.DisallowUnknownFields()
		if d.Decode(&input) != nil || d.Decode(new(any)) != io.EOF || len(input.Answers) > dialogue.MaxSteps {
			http.Error(w, "invalid simulation request or too many answers", http.StatusBadRequest)
			return
		}
		var scenario *dialogue.Scenario
		if input.Scenario != nil {
			var err error
			scenario, err = dialogue.Load(input.Scenario, input.Variables)
			if err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
		} else if len(input.Answers) < 1 || len(input.Answers) > 2 || len(input.Variables) > 0 {
			http.Error(w, "expected one or two answers for the default scenario", http.StatusBadRequest)
			return
		}
		for _, answer := range input.Answers {
			if strings.TrimSpace(answer) == "" {
				http.Error(w, "empty answer", http.StatusBadRequest)
				return
			}
		}
		ctx, cancel := context.WithTimeout(r.Context(), 45*time.Second)
		defer cancel()
		phone := &textPhone{answers: input.Answers, ready: make(chan struct{}, 1)}
		s := session.Session{
			Scenario:     scenario,
			ModelTimeout: 20 * time.Second, // CPU inference can be slow on a cold model.
			OnQuestion:   func() { phone.ready <- struct{}{} },
			Classify:     model,
			Listen:       listen,
			Speak: func(_ context.Context, text string, send session.Send) error {
				return send([]byte(text))
			},
		}
		result, err := s.Run(ctx, phone)
		if err != nil && !errors.Is(err, errNoAnswer) {
			http.Error(w, "simulation failed", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		response := simulation{Replies: phone.replies, Intent: result.Intent, ModelFailed: result.ModelFailed}
		if scenario != nil {
			response.Node = result.Node
		}
		json.NewEncoder(w).Encode(response)
	})
	return mux
}

var errNoAnswer = errors.New("no more simulated answers")

// A text frame stands in for audio. Release each answer only when the
// session starts listening for a new utterance.
type textPhone struct {
	answers []string
	replies []string
	ready   chan struct{}
}

func (p *textPhone) Read(ctx context.Context) ([]byte, error) {
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-p.ready:
		if len(p.answers) == 0 {
			return nil, errNoAnswer
		}
		text := p.answers[0]
		p.answers = p.answers[1:]
		return []byte(text), nil
	}
}

func (p *textPhone) Write(_ context.Context, b []byte) error {
	p.replies = append(p.replies, string(b))
	return nil
}
func (p *textPhone) Drain(context.Context) error { return nil }
func (p *textPhone) Clear(context.Context) error { return nil }
func (p *textPhone) Close() error                { return nil }

func listen(ctx context.Context, read session.Read, report session.Report) error {
	for id := uint64(1); ; id++ {
		b, err := read(ctx)
		if err != nil {
			return err
		}
		if err := report(session.Speech{ID: id, Text: string(b), Final: true}); err != nil {
			return err
		}
	}
}
