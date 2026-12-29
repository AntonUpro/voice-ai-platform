package session_test

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"
	"time"

	"github.com/AntonUpro/voice-ai-platform/services/voice-gateway/internal/session"
)

type blockedPhone struct {
	*phone
	clearErr error
}

func (p blockedPhone) Write(ctx context.Context, b []byte) error {
	if string(b) == "A2" {
		<-ctx.Done()
		return ctx.Err()
	}
	return p.phone.Write(ctx, b)
}
func (p blockedPhone) Clear(ctx context.Context) error {
	if p.clearErr != nil {
		return p.clearErr
	}
	return p.phone.Clear(ctx)
}

func TestInterrupt(t *testing.T) {
	for _, fail := range []bool{false, true} {
		synctest.Test(t, func(t *testing.T) {
			p := blockedPhone{phone: newPhone()}
			if fail {
				p.clearErr = errors.New("clear failed")
			}
			s := voice()
			late := make(chan error, 1)
			s.Speak = func(ctx context.Context, text string, send session.Send) error {
				if text == "Ответ принят" {
					return send([]byte("B"))
				}
				for _, frame := range []string{"A1", "A2", "queued"} {
					if err := send([]byte(frame)); err != nil {
						return err
					}
				}
				<-ctx.Done()
				late <- send([]byte("A3"))
				return ctx.Err()
			}
			s.Listen = func(ctx context.Context, _ session.Read, report session.Report) error {
				synctest.Wait()
				for _, e := range []session.Speech{
					{ID: 1, Text: "д"}, {ID: 1, Text: "да", Final: true}, {ID: 1, Text: "да", Final: true},
				} {
					if err := report(e); err != nil {
						return err
					}
				}
				<-ctx.Done()
				return ctx.Err()
			}
			_, err := s.Run(t.Context(), p)
			if !errors.Is(<-late, context.Canceled) {
				t.Fatal("late audio accepted")
			}
			if fail {
				if !errors.Is(err, p.clearErr) || len(p.out) != 1 {
					t.Fatal(err)
				}
			} else if err != nil || len(p.out) != 3 || <-p.out != "A1" || <-p.out != "clear" || <-p.out != "B" {
				t.Fatal("unexpected playback", err)
			}
		})
	}
}

func TestPlaybackLimits(t *testing.T) {
	for _, tc := range []struct {
		name   string
		frames int
		want   error
	}{
		{"blocked", 1, context.DeadlineExceeded}, {"overflow", 12, session.ErrOverflow},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				s := voice()
				p := blockedPhone{phone: newPhone()}
				s.Speak = func(ctx context.Context, text string, send session.Send) error {
					for i := 0; i < tc.frames; i++ {
						if err := send([]byte("A2")); err != nil {
							return err
						}
					}
					return nil
				}
				start := time.Now()
				_, err := s.Run(t.Context(), p)
				if !errors.Is(err, tc.want) {
					t.Fatalf("got %v, want %v", err, tc.want)
				}
				if tc.frames > 1 && time.Since(start) > time.Second {
					t.Fatal("overflow hidden by blocked writer")
				}
			})
		})
	}
}

func TestTwoInterruptions(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		p := newPhone()
		s := voice()
		s.Speak = func(ctx context.Context, text string, send session.Send) error {
			if err := send([]byte(text)); err != nil {
				return err
			}
			if text == "Ответ принят" {
				return nil
			}
			<-ctx.Done()
			return ctx.Err()
		}
		s.Listen = func(ctx context.Context, _ session.Read, report session.Report) error {
			synctest.Wait()
			report(session.Speech{ID: 1, Text: "что", Final: true})
			synctest.Wait()
			report(session.Speech{ID: 2, Text: "да", Final: true})
			<-ctx.Done()
			return ctx.Err()
		}
		_, err := s.Run(t.Context(), p)
		if err != nil || len(p.out) != 5 {
			t.Fatal(err, len(p.out))
		}
		for _, want := range []string{"Подтверждаете заказ?", "clear", "Уточните, пожалуйста, да или нет?", "clear", "Ответ принят"} {
			if got := <-p.out; got != want {
				t.Fatalf("got %q, want %q", got, want)
			}
		}
	})
}
