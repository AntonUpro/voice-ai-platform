package application

import (
	"context"
	"errors"
	"strings"
	"time"

	agents "github.com/AntonUpro/voice-ai-platform/services/platform/internal/agents/domain"
	identity "github.com/AntonUpro/voice-ai-platform/services/platform/internal/identity/application"
	"github.com/AntonUpro/voice-ai-platform/services/platform/internal/identity/domain"
)

var (
	ErrLimit   = errors.New("Недостаточно символов для синтеза в лимите тестирования организации.")
	ErrPreview = errors.New("voice synthesis unavailable")
	ErrPhrase  = errors.New("expected 1 to 200 characters")
)

type Synthesizer interface {
	Supports(model, language, unit string) bool
	Synthesize(context.Context, agents.Speech, string) ([]byte, error)
}

func (s Service) PreviewVoice(ctx context.Context, token, org string, speech *agents.Speech, text, requestID string) ([]byte, error) {
	text = strings.TrimSpace(text)
	quantity := agents.PreviewCharacters(text)
	var id string
	err := s.Repository.WithOrganization(ctx, token, org, true, func(role domain.Role, d Drafts) error {
		if !role.Allows(domain.PreviewVoice) {
			return identity.ErrForbidden
		}
		if len(requestID) > 128 || strings.ContainsRune(requestID, 0) {
			return ErrInvalid
		}
		if quantity == 0 {
			return ErrPhrase
		}
		if speech == nil {
			return ErrSpeech
		}
		model, ok := s.Models.ForOrganization(org).SynthesisModel(*speech)
		if !ok {
			return ErrSpeech
		}
		if !s.Synthesizer.Supports(model.ID, model.Language, model.Unit) {
			return ErrPreview
		}
		var err error
		id, err = d.ReservePreview(ctx, requestID, model.ID, model.Unit, quantity)
		return err
	})
	if err != nil {
		return nil, err
	}

	// Once admitted, finish accounting even if the browser changes the voice or closes.
	call, cancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
	defer cancel()
	wav, synthErr := s.Synthesizer.Synthesize(call, *speech, text)
	finish, stop := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer stop()
	if err := s.Repository.FinishPreview(finish, org, id, synthErr == nil); err != nil {
		return nil, err
	}
	if synthErr != nil {
		return nil, ErrPreview
	}
	return wav, nil
}
