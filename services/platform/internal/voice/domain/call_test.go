package domain

import (
	"testing"
	"time"
)

func TestOpenAtExpiry(t *testing.T) {
	now := time.Unix(100, 0)
	c := Call{Expires: now}
	if err := c.Open("owner", now, func() string { return "s" }); err != ErrDenied || c.Session != "" {
		t.Fatalf("expired admission: %+v, %v", c, err)
	}
}

func TestReplayAfterFinish(t *testing.T) {
	turn := Turn{Speaker: Agent, Text: "Заказ?"}
	c := Call{Turn: turn, Sequence: 1}
	if err := c.Finish(Outcome{Reason: "disconnected"}); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		sequence uint32
		turn     Turn
		want     error
	}{
		{1, turn, nil},
		{1, Turn{Speaker: Caller, Text: turn.Text}, ErrConflict},
		{1, Turn{Speaker: Agent, Text: "Другой вопрос"}, ErrConflict},
		{2, turn, ErrClosed},
	} {
		if err := c.Append(tc.sequence, tc.turn); err != tc.want || c.Sequence != 1 || c.Turn != turn {
			t.Fatalf("append %+v: got %v, call %+v", tc, err, c)
		}
	}
}
