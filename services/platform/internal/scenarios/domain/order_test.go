package domain_test

import (
	"encoding/json"
	"testing"

	"github.com/AntonUpro/voice-ai-platform/internal/dialogue"
	"github.com/AntonUpro/voice-ai-platform/services/platform/internal/scenarios/domain"
)

func TestOrderTemplate(t *testing.T) {
	first, second := domain.Order(), domain.Order()
	texts := first.Texts()
	texts.Question = ""
	first.SetTexts(texts)
	if first.Texts().Question != "" {
		t.Fatal("incomplete draft lost")
	}
	raw, err := json.Marshal(second)
	if err != nil {
		t.Fatal(err)
	}
	scenario, err := dialogue.Load(raw, nil)
	if err != nil {
		t.Fatal(err)
	}
	start := scenario.Start()
	if start.Text != "Здравствуйте! Подтверждаете заказ?" || start.Hybrid() {
		t.Fatal(start)
	}
	for answer, want := range map[string]string{"да": "Спасибо за согласие!", "нет": "Поняли, спасибо за ответ."} {
		if got := start.Next(answer); got.Outcome != dialogue.Finished || got.Text != want {
			t.Fatal(got)
		}
	}
	retry, ok := start.Silence()
	if !ok || retry.Text != "Уточните, пожалуйста, да или нет?" || retry.Next("?").Text != "Не удалось уточнить ответ. До свидания!" {
		t.Fatal(retry)
	}
}
