package domain

import (
	"errors"
	"testing"
	"time"
)

func TestOutcome(t *testing.T) {
	if Outcome(nil, 3) != (Delivery{Sent: true}) || Outcome(ErrRejected, 0) != (Delivery{}) {
		t.Fatal("terminal outcome")
	}
	for n, want := range map[int]int{0: 1, 1: 2, 2: 4, 9: 512, 30: 512} {
		if got := Outcome(errors.New("temporary"), n); got != (Delivery{RetryAfter: time.Duration(want) * time.Second}) {
			t.Errorf("attempt %d: %v", n, got)
		}
	}
}
