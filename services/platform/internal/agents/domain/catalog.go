package domain

import (
	"errors"
	"regexp"
	"slices"

	"github.com/AntonUpro/voice-ai-platform/internal/organization"
)

type Range struct{ Min, Max int32 }

type Voice struct {
	ID, Name string
	WAV      []byte `json:"-"`
}

type ModelKind string

const (
	ASR ModelKind = "asr"
	TTS ModelKind = "tts"
	LLM ModelKind = "llm"
)

type Model struct {
	Kind                                  ModelKind
	ID, Language, Unit, UnavailableReason string
	Streaming                             bool
	Organizations                         []string
	Voices                                []Voice
	SpeedPercent, PitchSemitones          *Range
}

type Catalog []Model

var identifier = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)

func (c Catalog) Validate() error {
	seen := map[string]bool{}
	for _, m := range c {
		if !identifier.MatchString(m.ID) || seen[m.ID] || m.Language == "" || m.Unit == "" || (m.Kind != ASR && m.Kind != TTS && m.Kind != LLM) {
			return errors.New("invalid or duplicate model")
		}
		seen[m.ID] = true
		for _, org := range m.Organizations {
			if !organization.ValidID(org) {
				return errors.New("invalid model organization")
			}
		}
		if m.Kind != TTS && (len(m.Voices) > 0 || m.SpeedPercent != nil || m.PitchSemitones != nil) {
			return errors.New("voice settings require tts")
		}
		if r := m.SpeedPercent; r != nil && (r.Min < 50 || r.Min > 100 || r.Max < 100 || r.Max > 200) {
			return errors.New("invalid speed range")
		}
		if r := m.PitchSemitones; r != nil && (r.Min < -12 || r.Min > 0 || r.Max < 0 || r.Max > 12) {
			return errors.New("invalid pitch range")
		}
		voices := map[string]bool{}
		for _, v := range m.Voices {
			if !identifier.MatchString(v.ID) || voices[v.ID] || v.Name == "" {
				return errors.New("invalid or duplicate voice")
			}
			voices[v.ID] = true
		}
	}
	return nil
}

func (c Catalog) ForOrganization(org string) Catalog {
	var out Catalog
	for _, m := range c {
		if m.Organizations == nil || slices.Contains(m.Organizations, org) {
			out = append(out, m)
		}
	}
	return out
}

type Speech struct {
	Language, Voice, ASR, TTS, LLM string
	SpeedPercent, PitchSemitones   *int32
}

func (r *Range) allows(value *int32) bool {
	return value == nil || r != nil && *value >= r.Min && *value <= r.Max
}

func (c Catalog) Voice(tts, voice string) (Voice, bool) {
	for _, m := range c {
		if m.Kind == TTS && m.ID == tts && m.UnavailableReason == "" {
			for _, v := range m.Voices {
				if v.ID == voice {
					return v, true
				}
			}
		}
	}
	return Voice{}, false
}

func (c Catalog) SynthesisModel(s Speech) (Model, bool) {
	if _, ok := c.Voice(s.TTS, s.Voice); ok {
		for _, m := range c {
			if m.ID == s.TTS && m.Language == s.Language && m.SpeedPercent.allows(s.SpeedPercent) && m.PitchSemitones.allows(s.PitchSemitones) {
				return m, true
			}
		}
	}
	return Model{}, false
}

func (c Catalog) Accepts(s Speech) bool {
	return c.Incompatibility(&s, s.Language, true) == ""
}

// Incompatibility checks the selected providers without choosing replacements.
func (c Catalog) Incompatibility(s *Speech, language string, requireLLM bool) string {
	if s == nil {
		return "Сначала настройте речь агента"
	}
	if s.Language != language {
		return "Язык агента не совпадает с языком сценария (" + language + ")"
	}
	for _, m := range c {
		if m.UnavailableReason == "" {
			continue
		}
		if (m.Kind == ASR && m.ID == s.ASR) || (m.Kind == TTS && m.ID == s.TTS) || (requireLLM && m.Kind == LLM && m.ID == s.LLM) {
			return "Модель " + m.ID + " недоступна. " + m.UnavailableReason
		}
	}
	if _, ok := c.SynthesisModel(*s); !ok {
		return "Проверьте доступность модели синтеза, голоса и параметров речи"
	}
	var asr, llm bool
	for _, m := range c {
		if m.Language != s.Language || m.UnavailableReason != "" {
			continue
		}
		switch m.Kind {
		case ASR:
			asr = asr || m.ID == s.ASR
		case LLM:
			llm = llm || m.ID == s.LLM
		}
	}
	if !asr {
		return "Модель распознавания недоступна или не поддерживает язык сценария"
	}
	if requireLLM && !llm {
		return "Для Hybrid нужна доступная языковая модель с поддержкой языка сценария"
	}
	return ""
}
