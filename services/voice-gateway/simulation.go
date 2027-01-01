package main

import (
	"bytes"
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

type classifier func(context.Context, dialogue.Question, string) (dialogue.Intent, error)

type simulationEvent struct {
	Type string `json:"type"`
	Text string `json:"text,omitempty"`
}

// Keep the raw fields until we can distinguish an omitted list from null.
func parseEvents(answers, events json.RawMessage) ([]simulationEvent, error) {
	if answers != nil && events != nil {
		return nil, errors.New("use either answers or events")
	}
	var result []simulationEvent
	switch {
	case answers != nil:
		var texts []string
		if json.Unmarshal(answers, &texts) != nil || texts == nil {
			return nil, errors.New("expected an array of answers")
		}
		for _, text := range texts {
			result = append(result, simulationEvent{Type: "text", Text: text})
		}
	case events != nil:
		d := json.NewDecoder(bytes.NewReader(events))
		d.DisallowUnknownFields()
		if d.Decode(&result) != nil || result == nil {
			return nil, errors.New("expected an array of events")
		}
	}
	if len(result) > dialogue.MaxSteps {
		return nil, errors.New("too many simulation events")
	}
	for _, e := range result {
		if e.Type == "text" && strings.TrimSpace(e.Text) != "" || e.Type == "silence" && e.Text == "" {
			continue
		}
		return nil, errors.New("expected nonempty text or silence")
	}
	return result, nil
}

type simulation struct {
	Result      *dialogue.Result `json:"result,omitempty"`
	Reason      string           `json:"reason,omitempty"`
	Replies     []string         `json:"replies"`
	Intent      dialogue.Intent  `json:"intent,omitempty"`
	Node        string           `json:"node,omitempty"`
	Outcome     dialogue.Outcome `json:"outcome,omitempty"`
	ModelFailed bool             `json:"model_failed,omitempty"`
}

func routes(model classifier) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health/ready", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
	mux.HandleFunc("POST /simulate", func(w http.ResponseWriter, r *http.Request) {
		var input struct {
			Answers   json.RawMessage   `json:"answers"`
			Events    json.RawMessage   `json:"events"`
			Scenario  json.RawMessage   `json:"scenario"`
			Variables map[string]string `json:"variables"`
		}
		d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10))
		d.DisallowUnknownFields()
		if d.Decode(&input) != nil || d.Decode(new(any)) != io.EOF {
			http.Error(w, "invalid simulation request", http.StatusBadRequest)
			return
		}
		events, err := parseEvents(input.Answers, input.Events)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		var scenario *dialogue.Scenario
		if input.Scenario != nil {
			scenario, err = dialogue.Load(input.Scenario, input.Variables)
			if err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
		} else if len(events) < 1 || len(events) > 2 || len(input.Variables) > 0 {
			http.Error(w, "expected one or two events for the default scenario", http.StatusBadRequest)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 45*time.Second)
		defer cancel()
		phone := &textPhone{events: events, answers: make(chan string, 1), silence: make(chan time.Time, 1)}
		s := session.Session{
			Scenario:     scenario,
			ModelTimeout: 20 * time.Second, // CPU inference can be slow on a cold model.
			OnQuestion:   phone.onQuestion,
			SilenceTimer: func() <-chan time.Time { return phone.silence },
			Classify:     model,
			Listen:       listen,
			Speak: func(_ context.Context, text string, send session.Send) error {
				return send([]byte(text))
			},
		}
		result, err := s.Run(ctx, phone)
		response := simulation{Replies: phone.replies, Intent: result.Intent, ModelFailed: result.ModelFailed}
		if errors.Is(err, session.ErrSilence) {
			response.Reason = "silence"
		} else if err != nil && !errors.Is(err, errNoAnswer) {
			http.Error(w, "simulation failed", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		if scenario != nil {
			response.Node = result.Node
			response.Outcome = result.Outcome
			response.Result = result.BusinessResult
		}
		json.NewEncoder(w).Encode(response)
	})
	return mux
}

var errNoAnswer = errors.New("no more simulated answers")

// Each finished question releases exactly one event. Silence reaches the
// session timer directly, without creating an utterance or a transcript.
type textPhone struct {
	events  []simulationEvent
	replies []string
	answers chan string
	silence chan time.Time
}

func (p *textPhone) onQuestion() {
	if len(p.events) == 0 {
		close(p.answers)
		return
	}
	event := p.events[0]
	p.events = p.events[1:]
	if event.Type == "silence" {
		p.silence <- time.Time{}
		return
	}
	p.answers <- event.Text
}

func (p *textPhone) Read(ctx context.Context) ([]byte, error) {
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case text, ok := <-p.answers:
		if !ok {
			return nil, errNoAnswer
		}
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
