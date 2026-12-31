package silero

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"github.com/AntonUpro/voice-ai-platform/services/platform/internal/agents/domain"
)

type Client struct{ URL string }

func (c Client) Supports(model, language, unit string) bool {
	return model == "silero-v5-6-ru" && language == "ru" && unit == "character"
}

func (c Client) Synthesize(ctx context.Context, s domain.Speech, text string) ([]byte, error) {
	data, err := json.Marshal(struct {
		Model string `json:"model"`
		Voice string `json:"voice"`
		Speed *int32 `json:"speedPercent,omitempty"`
		Pitch *int32 `json:"pitchSemitones,omitempty"`
		Text  string `json:"text"`
	}{s.TTS, s.Voice, s.SpeedPercent, s.PitchSemitones, text})
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.URL+"/voice-preview", bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	client := http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, errors.New("synthesis failed")
	}
	const limit = 3 << 20
	wav, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil || len(wav) > limit || len(wav) <= 44 || string(wav[:4]) != "RIFF" || string(wav[8:16]) != "WAVEfmt " || string(wav[36:40]) != "data" ||
		binary.LittleEndian.Uint32(wav[40:]) != uint32(len(wav)-44) {
		return nil, errors.New("invalid preview audio")
	}
	return wav, nil
}
