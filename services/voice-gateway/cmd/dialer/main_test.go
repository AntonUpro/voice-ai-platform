package main

import (
	"net/http/httptest"
	"testing"

	"github.com/AntonUpro/voice-ai-platform/services/voice-gateway/internal/audiosocket"
)

func TestMonitor(t *testing.T) {
	mux := monitor(new(audiosocket.Server))
	for path, want := range map[string]int{"/health/ready": 503, "/metrics": 200, "/simulate": 404} {
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		if w.Code != want {
			t.Errorf("%s: %d", path, w.Code)
		}
	}
}

func TestInvalidLimit(t *testing.T) {
	for _, raw := range []string{"0", "-1", "101", "five"} {
		t.Setenv("VOICE_MAX_CALLS", raw)
		if err := run(); err == nil || err.Error() != "VOICE_MAX_CALLS must be 1..100" {
			t.Fatalf("limit %q: %v", raw, err)
		}
	}
}
