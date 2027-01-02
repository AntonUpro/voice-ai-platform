package application_test

import (
	"context"
	"testing"

	"github.com/AntonUpro/voice-ai-platform/services/platform/internal/agents/application"
	"github.com/AntonUpro/voice-ai-platform/services/platform/internal/agents/domain"
	roles "github.com/AntonUpro/voice-ai-platform/services/platform/internal/identity/domain"
)

type history struct {
	application.Repository
	application.Drafts
	current application.Agent
	first   application.Version
}

func (h *history) WithOrganization(_ context.Context, _, _ string, _ bool, fn func(roles.Role, application.Drafts) error) error {
	return fn(roles.Admin, h)
}
func (h *history) Get(context.Context, string) (application.Agent, error) { return h.current, nil }
func (h *history) Version(context.Context, string, int32) (application.Version, error) {
	return h.first, nil
}
func (h *history) RestoreWithAudit(_ context.Context, a application.Agent, _ int32) (application.Agent, error) {
	a.Revision++
	h.current = a
	return a, nil
}

func TestPublishRechecksModelsAfterRestore(t *testing.T) {
	const id = "11111111-1111-4111-8111-111111111111"
	speech := &domain.Speech{Language: "ru", TTS: "tts", Voice: "voice", ASR: "asr", LLM: "llm"}
	h := &history{
		current: application.Agent{ID: id, Revision: 4, Published: &application.Version{Number: 2}},
		first:   application.Version{Number: 1, Configuration: application.Configuration{Name: "Анна", Speech: speech}},
	}
	s := application.Service{Repository: h, Models: domain.Catalog{
		{ID: "asr", Language: "ru", Kind: domain.ASR},
		{ID: "tts", Language: "ru", Kind: domain.TTS, Voices: []domain.Voice{{ID: "voice"}}},
		{ID: "llm", Language: "ru", Kind: domain.LLM},
	}}
	draft, err := s.Restore(t.Context(), "", "org", id, 1, 4)
	if err != nil || !s.Compatible("org", draft) || draft.Revision != 5 || draft.Published.Number != 2 {
		t.Fatal(draft, err)
	}
	s.Models[0].UnavailableReason = "offline"
	if _, err := s.Publish(t.Context(), "", "org", id, draft.Revision, ""); err != application.ErrSpeech {
		t.Fatal("unavailable model", err)
	}
	s.Models[0].UnavailableReason = ""
	s.Models[0].Language = "en"
	if _, err := s.Publish(t.Context(), "", "org", id, draft.Revision, ""); err != application.ErrSpeech {
		t.Fatal("incompatible model", err)
	}
}
