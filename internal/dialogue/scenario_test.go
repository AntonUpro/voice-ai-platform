package dialogue_test

import (
	"github.com/AntonUpro/voice-ai-platform/internal/dialogue"
	"testing"
)

func TestOrderConfirmation(t *testing.T) {
	for _, tc := range []struct {
		input string
		want  dialogue.Intent
	}{
		{" Да! ", dialogue.Yes}, {"нет.", dialogue.No}, {"да нет", dialogue.Unknown}, {"не знаю", dialogue.Unknown},
	} {
		t.Run(tc.input, func(t *testing.T) {
			s := dialogue.Start()
			if s.Text != "Подтверждаете заказ?" {
				t.Fatal(s)
			}
			s = s.Next(tc.input)
			if tc.want == dialogue.Unknown {
				if s.Done() || s.Text != "Уточните, пожалуйста, да или нет?" {
					t.Fatal(s)
				}
				s = s.Next(tc.input)
			}
			if !s.Done() || s.Intent != tc.want || s.Next("да") != s {
				t.Fatal(s)
			}
		})
	}
}
