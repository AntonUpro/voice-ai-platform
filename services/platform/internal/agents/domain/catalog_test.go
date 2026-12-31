package domain_test

import (
	"testing"

	"github.com/AntonUpro/voice-ai-platform/services/platform/internal/agents/domain"
)

func TestCatalogRejectsIncompatibleSpeechWithoutProviderFallback(t *testing.T) {
	const org = "11111111-1111-4111-8111-111111111111"
	catalog := domain.Catalog{
		{ID: "recognition", Kind: "asr", Language: "ru", Unit: "second"},
		{ID: "english", Kind: "asr", Language: "en", Unit: "second"},
		{ID: "first", Kind: "tts", Language: "ru", Unit: "character", Voices: []domain.Voice{{ID: "anna", Name: "Анна"}}},
		{ID: "second", Kind: "tts", Language: "ru", Unit: "character", Voices: []domain.Voice{{ID: "alex", Name: "Алексей"}}, SpeedPercent: &domain.Range{Min: 80, Max: 120}},
		{ID: "local", Kind: "llm", Language: "ru", Unit: "token"},
		{ID: "private", Kind: "llm", Language: "ru", Unit: "token", Organizations: []string{org}},
		{ID: "offline", Kind: "llm", Language: "ru", Unit: "token", UnavailableReason: "Профилактика"},
	}
	if err := catalog.Validate(); err != nil {
		t.Fatal(err)
	}
	valid := domain.Speech{Language: "ru", ASR: "recognition", TTS: "second", Voice: "alex", LLM: "private", SpeedPercent: new(int32(110))}
	if !catalog.ForOrganization(org).Accepts(valid) {
		t.Fatal("allowed combination rejected")
	}
	if catalog.ForOrganization("22222222-2222-4222-8222-222222222222").Accepts(valid) {
		t.Fatal("private model replaced or exposed")
	}
	for name, change := range map[string]func(*domain.Speech){
		"disabled":           func(s *domain.Speech) { s.LLM = "offline" },
		"missing":            func(s *domain.Speech) { s.LLM = "" },
		"wrong language":     func(s *domain.Speech) { s.ASR = "english" },
		"wrong kind":         func(s *domain.Speech) { s.ASR = "local" },
		"different provider": func(s *domain.Speech) { s.Voice = "anna" },
		"unsupported pitch":  func(s *domain.Speech) { s.PitchSemitones = new(int32(0)) },
		"speed limit":        func(s *domain.Speech) { s.SpeedPercent = new(int32(121)) },
	} {
		s := valid
		change(&s)
		if catalog.ForOrganization(org).Accepts(s) {
			t.Errorf("%s accepted", name)
		}
	}
}
