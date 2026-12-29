package speech

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"strings"
	"sync/atomic"
	"time"

	"github.com/AntonUpro/voice-ai-platform/services/voice-gateway/internal/session"
	"github.com/gorilla/websocket"
)

func loud(frame []byte) bool {
	var energy int64
	for i := 0; i < len(frame); i += 2 {
		v := int64(int16(binary.LittleEndian.Uint16(frame[i:])))
		energy += v * v
	}
	return energy > int64(len(frame)/2)*400*400
}

const frameSize = 320 // 20 ms PCM16LE at 8 kHz

// Listen keeps ten frames of pre-roll and owns both utterance boundaries.
func (c *Client) Listen(ctx context.Context, read session.Read, report session.Report) error {
	var pending []byte
	next := func(ctx context.Context) ([]byte, error) {
		for len(pending) < frameSize {
			b, err := read(ctx)
			if err != nil {
				return nil, err
			}
			pending = append(pending, b...)
		}
		frame := pending[:frameSize]
		pending = pending[frameSize:]
		return frame, nil
	}
	for id := uint64(1); ; id++ {
		var prefix []byte
		for voiced := 0; voiced < 3; {
			frame, err := next(ctx)
			if err != nil {
				return err
			}
			prefix = append(prefix, frame...)
			if len(prefix) > 10*frameSize {
				prefix = prefix[frameSize:]
			}
			if loud(frame) {
				voiced++
			} else {
				voiced = 0
			}
		}
		if err := report(session.Speech{ID: id}); err != nil {
			return err
		}
		if err := c.utterance(ctx, id, prefix, next, report); err != nil {
			return err
		}
	}
}

// One socket per utterance binds every hypothesis to the same local ID.
// Read hypotheses concurrently so Whisper never has to wait for another frame.
func (c *Client) utterance(parent context.Context, id uint64, prefix []byte, next session.Read, report session.Report) error {
	ctx, cancel := context.WithTimeout(parent, 17*time.Second) // 8 s of audio + 9 s for ASR
	defer cancel()
	dialer := websocket.Dialer{HandshakeTimeout: 3 * time.Second}
	ws, _, err := dialer.DialContext(ctx, "ws"+strings.TrimPrefix(c.base, "http")+"/ws/stt", nil)
	if err != nil {
		return err
	}
	defer ws.Close()
	stop := context.AfterFunc(ctx, func() { ws.Close() })
	defer stop()
	ws.SetReadLimit(8192)
	var ended atomic.Bool
	done := make(chan error, 1)
	go func() {
		err := hypotheses(ws, id, &ended, report)
		cancel()
		done <- err
	}()
	err = sendAudio(ctx, ws, prefix, next, &ended)
	if err != nil && ctx.Err() == nil {
		cancel()
		<-done
		return err
	}
	result := <-done
	if parent.Err() != nil {
		return parent.Err()
	}
	if ctx.Err() == context.DeadlineExceeded {
		return ctx.Err()
	}
	return result
}

func sendAudio(ctx context.Context, ws *websocket.Conn, pcm []byte, next session.Read, ended *atomic.Bool) error {
	quiet := 0
	for frames := len(pcm) / frameSize; ; frames++ {
		// Duplicate each telephone sample for Whisper's 16 kHz PCM input.
		chunk := make([]byte, 2*len(pcm))
		for i := 0; i < len(pcm); i += 2 {
			copy(chunk[2*i:], pcm[i:i+2])
			copy(chunk[2*i+2:], pcm[i:i+2])
		}
		if err := ws.WriteMessage(websocket.BinaryMessage, chunk); err != nil {
			return err
		}
		if quiet >= 30 || frames >= 400 {
			ended.Store(true)
			return ws.WriteJSON(map[string]string{"type": "end"})
		}
		var err error
		pcm, err = next(ctx)
		if err != nil {
			return err
		}
		if loud(pcm) {
			quiet = 0
		} else {
			quiet++
		}
	}
}

func hypotheses(ws *websocket.Conn, id uint64, ended *atomic.Bool, report session.Report) error {
	for {
		kind, b, err := ws.ReadMessage()
		if err != nil {
			return err
		}
		var msg struct {
			Type string
			Text *string
		}
		if kind != websocket.TextMessage || json.Unmarshal(b, &msg) != nil || msg.Text == nil {
			return errors.New("invalid ASR message")
		}
		text := strings.TrimSpace(*msg.Text)
		switch msg.Type {
		case "partial":
			if text == "" {
				return errors.New("empty ASR partial")
			}
		case "final":
			if !ended.Load() {
				return errors.New("premature ASR final")
			}
		default:
			return errors.New("unknown ASR message")
		}
		final := msg.Type == "final"
		if err := report(session.Speech{ID: id, Text: text, Final: final}); err != nil || final {
			return err
		}
	}
}
