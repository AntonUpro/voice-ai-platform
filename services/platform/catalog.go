package main

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"

	"github.com/AntonUpro/voice-ai-platform/services/platform/internal/agents/domain"
	"github.com/AntonUpro/voice-ai-platform/services/platform/internal/agents/wav"
)

//go:embed models.json
var defaultModels []byte

func loadCatalog(path, samples string) (domain.Catalog, error) {
	data := defaultModels
	if path != "" {
		var err error
		data, err = os.ReadFile(path)
		if err != nil {
			return nil, err
		}
	}
	var models domain.Catalog
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&models); err != nil {
		return nil, err
	}
	if dec.Decode(new(any)) != io.EOF {
		return nil, errors.New("trailing model configuration")
	}
	if err := models.Validate(); err != nil {
		return nil, err
	}
	for _, m := range models {
		if m.UnavailableReason != "" {
			continue
		}
		for i, v := range m.Voices {
			m.Voices[i].WAV = readSample(filepath.Join(samples, m.ID, v.ID+".wav"))
		}
	}
	return models, nil
}

// Standard samples are short mono PCM16 files with a canonical WAV header.
func readSample(path string) []byte {
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()
	const limit = 2 << 20
	b, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil || len(b) > limit || !wav.Valid(b) {
		return nil
	}
	return b
}
