package audiosocket

import (
	"testing"
	"time"
)

func TestLatencyWindow(t *testing.T) {
	var w window
	if w.snapshot() != (Latency{}) {
		t.Fatal("empty window")
	}
	for i := 100; i > 0; i-- {
		w.add(time.Duration(i) * time.Millisecond)
	}
	if got := w.snapshot(); got != (Latency{100, 50, 95}) {
		t.Fatal(got)
	}
	for range 1024 {
		w.add(1500 * time.Microsecond)
	}
	if got := w.snapshot(); got != (Latency{1124, 1.5, 1.5}) {
		t.Fatal(got)
	}
}
