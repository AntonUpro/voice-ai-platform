package domain_test

import (
	"github.com/AntonUpro/voice-ai-platform/services/platform/internal/agents/domain"
	"strings"
	"testing"
)

func TestPreviewCharacters(t *testing.T) {
	for text, want := range map[string]int{" ": 0, "а\x00б": 0, " я ": 1, strings.Repeat("😀", 200): 200, strings.Repeat("я", 201): 0} {
		if got := domain.PreviewCharacters(text); got != want {
			t.Errorf("got %d, want %d", got, want)
		}
	}
}
