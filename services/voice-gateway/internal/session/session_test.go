package session_test

import (
	"context"
	"errors"
	"github.com/AntonUpro/voice-ai-platform/internal/dialogue"
	"github.com/AntonUpro/voice-ai-platform/services/voice-gateway/internal/session"
	"io"
	"testing"
	"testing/synctest"
	"time"
)

type phone struct {
	in     chan []byte
	out    chan string
	closed chan struct{}
}

func newPhone() *phone {
	return &phone{make(chan []byte, 4), make(chan string, 10), make(chan struct{})}
}
func (p *phone) Read(ctx context.Context) ([]byte, error) {
	select {
	case b, ok := <-p.in:
		if !ok {
			return nil, io.EOF
		}
		return b, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}
func (p *phone) Write(ctx context.Context, b []byte) error {
	select {
	case p.out <- string(b):
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
func (p *phone) Clear(context.Context) error { p.out <- "clear"; return nil }
func (p *phone) Drain(context.Context) error { return nil }
func (p *phone) Close() error                { close(p.closed); return nil }

func voice() session.Session {
	return session.Session{
		Listen: func(ctx context.Context, read session.Read, emit session.Report) error {
			for {
				b, err := read(ctx)
				if err != nil {
					return err
				}
				if err := emit(session.Speech{ID: 1, Text: string(b), Final: true}); err != nil {
					return err
				}
			}
		},
		Speak: func(ctx context.Context, text string, send session.Send) error { return send([]byte(text)) },
	}
}

func TestConversation(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		p := newPhone()
		go func() { synctest.Wait(); p.in <- []byte("да") }()
		result, err := voice().Run(t.Context(), p)
		if err != nil || result.Intent != dialogue.Yes {
			t.Fatal(result, err)
		}
		if len(p.out) != 2 || <-p.out != "Подтверждаете заказ?" || <-p.out != "Ответ принят" {
			t.Fatal("unexpected playback")
		}
		<-p.closed
	})
}

func TestSessionStops(t *testing.T) {
	for _, tc := range []struct {
		name string
		want error
	}{
		{"silence", session.ErrSilence}, {"disconnect", session.ErrDisconnected}, {"cancel", context.Canceled},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				ctx, cancel := context.WithCancel(t.Context())
				defer cancel()
				p := newPhone()
				go func() {
					synctest.Wait()
					switch tc.name {
					case "disconnect":
						close(p.in)
					case "cancel":
						cancel()
					}
				}()
				_, err := voice().Run(ctx, p)
				if !errors.Is(err, tc.want) {
					t.Fatal(err)
				}
				<-p.closed
			})
		})
	}
}

func TestIndependentCalls(t *testing.T) {
	s := voice()
	for _, tc := range []struct {
		input string
		want  dialogue.Intent
	}{{"да", dialogue.Yes}, {"нет", dialogue.No}} {
		t.Run(tc.input, func(t *testing.T) {
			t.Parallel()
			p := newPhone()
			p.in <- []byte(tc.input)
			r, err := s.Run(t.Context(), p)
			if err != nil || r.Intent != tc.want {
				t.Fatal(r, err)
			}
		})
	}
}

func TestModelTimeoutAndClarification(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := voice()
		s.Classify = func(ctx context.Context, _ dialogue.Question, text string) (dialogue.Intent, error) {
			<-ctx.Done()
			return dialogue.Yes, ctx.Err()
		}
		s.Listen = func(ctx context.Context, _ session.Read, report session.Report) error {
			synctest.Wait()
			report(session.Speech{ID: 1, Text: "не знаю", Final: true})
			// Wait for the model deadline and clarification.
			<-time.After(4 * time.Second)
			synctest.Wait()
			report(session.Speech{ID: 1, Text: "да", Final: true})
			report(session.Speech{ID: 2, Text: "нет", Final: true})
			<-ctx.Done()
			return ctx.Err()
		}
		p := newPhone()
		result, err := s.Run(t.Context(), p)
		if err != nil || !result.ModelFailed || result.Intent != dialogue.No || len(p.out) != 3 {
			t.Fatal(result, err)
		}
	})
}

func TestCorrectionDuringModelRequest(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := voice()
		started := make(chan struct{})
		s.Classify = func(ctx context.Context, _ dialogue.Question, text string) (dialogue.Intent, error) {
			close(started)
			<-ctx.Done()
			return dialogue.Yes, nil
		}
		s.Listen = func(ctx context.Context, _ session.Read, report session.Report) error {
			synctest.Wait()
			report(session.Speech{ID: 1, Text: "конечно", Final: true})
			<-started
			report(session.Speech{ID: 2, Text: "нет", Final: true})
			<-ctx.Done()
			return ctx.Err()
		}
		r, err := s.Run(t.Context(), newPhone())
		if err != nil || r.Intent != dialogue.No || r.ModelFailed {
			t.Fatal(r, err)
		}
	})
}

func TestTranscript(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		p := newPhone()
		s := voice()
		var got []session.Turn
		s.OnTurn = func(turn session.Turn) error { got = append(got, turn); return nil }
		s.Listen = func(ctx context.Context, _ session.Read, report session.Report) error {
			for _, e := range []session.Speech{{ID: 1, Text: "нет"}, {ID: 1, Text: "да", Final: true}, {ID: 1, Text: "нет", Final: true}} {
				if err := report(e); err != nil {
					return err
				}
			}
			<-ctx.Done()
			return ctx.Err()
		}
		_, err := s.Run(t.Context(), p)
		if err != nil || len(got) != 3 || got[0] != (session.Turn{Agent: true, Text: "Подтверждаете заказ?"}) || got[1] != (session.Turn{Text: "да"}) || got[2] != (session.Turn{Agent: true, Text: "Ответ принят"}) {
			t.Fatal(got, err)
		}
	})
}

func TestScriptedSilence(t *testing.T) {
	g, err := dialogue.Load([]byte(`{"start_node":"q","nodes":{
 "q":{"type":"question","text":"Алло?","transitions":{"yes":"end","no":"end","unknown":"end","silence":"bye"}},
 "end":{"type":"finish","text":"Спасибо"},
 "bye":{"type":"finish","text":"Не слышу вас"}}}`), nil)
	if err != nil {
		t.Fatal(err)
	}
	synctest.Test(t, func(t *testing.T) {
		s := voice()
		s.Scenario = g
		p := newPhone()
		s.OnTurn = func(turn session.Turn) error {
			if !turn.Agent {
				t.Errorf("silence created a caller transcript: %v", turn)
			}
			return nil
		}
		start := time.Now()
		result, err := s.Run(t.Context(), p)
		if elapsed := time.Since(start); elapsed != 15*time.Second {
			t.Fatalf("silence after %s", elapsed)
		}
		if err != nil || result.Intent != dialogue.Unknown || result.Outcome != dialogue.Finished || result.Node != "bye" || len(p.out) != 2 || <-p.out != "Алло?" || <-p.out != "Не слышу вас" {
			t.Fatal(result, err)
		}
		<-p.closed
	})
}

func TestSessionOutcome(t *testing.T) {
	g, err := dialogue.Load([]byte(`{"start_node":"q","max_steps":1,"nodes":{
 "q":{"type":"question","text":"Заказ?","transitions":{"yes":"end","no":"end","unknown":"end"}},
 "end":{"type":"finish","text":"Спасибо"}}}`), nil)
	if err != nil {
		t.Fatal(err)
	}
	synctest.Test(t, func(t *testing.T) {
		s := voice()
		s.Scenario = g
		p := newPhone()
		s.OnQuestion = func() { p.in <- []byte("да") }
		result, err := s.Run(t.Context(), p)
		if err != nil || result.Outcome != dialogue.MaxStepsReached || result.Node != "" || result.Intent != dialogue.Unknown {
			t.Fatal(result, err)
		}
	})
}

func TestModelIntentValidation(t *testing.T) {
	for _, tc := range []struct {
		reply  dialogue.Intent
		err    error
		failed bool
	}{
		{dialogue.Unknown, nil, false},
		{"accepted", nil, true},
		{"silence", nil, true},
		{dialogue.Repeat, nil, true},
		{dialogue.Yes, errors.New("offline"), true},
	} {
		t.Run(string(tc.reply), func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				s := voice()
				s.Classify = func(context.Context, dialogue.Question, string) (dialogue.Intent, error) { return tc.reply, tc.err }
				s.Listen = func(ctx context.Context, _ session.Read, report session.Report) error {
					synctest.Wait()
					report(session.Speech{ID: 1, Text: "не уверен", Final: true})
					synctest.Wait()
					report(session.Speech{ID: 2, Text: "не уверен", Final: true})
					<-ctx.Done()
					return ctx.Err()
				}
				result, err := s.Run(t.Context(), newPhone())
				if err != nil || result.Node != "unresolved" || result.Intent != dialogue.Unknown || result.ModelFailed != tc.failed {
					t.Fatal(result, err)
				}
			})
		})
	}
}

func TestLatePredictionAfterNextQuestion(t *testing.T) {
	g, err := dialogue.Load([]byte(`{"mode":"hybrid","start_node":"order","nodes":{
 "order":{"type":"question","text":"Заказ?","transitions":{"yes":"date","no":"other","unknown":"other"}},
 "date":{"type":"question","text":"Завтра?","transitions":{"yes":"other","no":"later","unknown":"other"}},
 "later":{"type":"finish","text":"Перенос"},
 "other":{"type":"finish","text":"Конец"}}}`), nil)
	if err != nil {
		t.Fatal(err)
	}
	synctest.Test(t, func(t *testing.T) {
		s := voice()
		s.Scenario = g
		started, canceled, release := make(chan struct{}), make(chan struct{}), make(chan struct{})
		s.Classify = func(ctx context.Context, q dialogue.Question, _ string) (dialogue.Intent, error) {
			if q.Template != "Заказ?" {
				t.Error("wrong question")
			}
			close(started)
			<-ctx.Done()
			close(canceled)
			<-release
			return dialogue.Yes, nil
		}
		s.Listen = func(ctx context.Context, _ session.Read, report session.Report) error {
			synctest.Wait()
			report(session.Speech{ID: 1, Text: "кажется", Final: true})
			<-started
			report(session.Speech{ID: 2, Text: "да", Final: true})
			<-canceled
			synctest.Wait()
			close(release)
			synctest.Wait()
			report(session.Speech{ID: 3, Text: "нет", Final: true})
			<-ctx.Done()
			return ctx.Err()
		}
		p := newPhone()
		result, err := s.Run(t.Context(), p)
		if err != nil || result.ModelFailed || result.Node != "later" || len(p.out) != 3 || <-p.out != "Заказ?" || <-p.out != "Завтра?" || <-p.out != "Перенос" {
			t.Fatal(result, err)
		}
	})
}
