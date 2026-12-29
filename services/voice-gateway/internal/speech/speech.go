// Package speech adapts the local speech service to 8 kHz telephone audio.
package speech

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/AntonUpro/voice-ai-platform/services/voice-gateway/internal/session"
)

type Client struct {
	base string
	http *http.Client
}

func New(base string) *Client {
	return &Client{base, &http.Client{Timeout: 9 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
}

func (c *Client) post(ctx context.Context, path, kind string, body []byte, limit int64) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.base+path, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", kind)
	res, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return nil, fmt.Errorf("%s returned %d", path, res.StatusCode)
	}
	b, err := io.ReadAll(io.LimitReader(res.Body, limit+1))
	if err != nil {
		return nil, err
	}
	if len(b) == 0 || int64(len(b)) > limit {
		return nil, errors.New("invalid speech response size")
	}
	return b, nil
}

func (c *Client) Speak(ctx context.Context, text string, send session.Send) error {
	payload, _ := json.Marshal(map[string]string{"text": text, "format": "raw"})
	pcm, err := c.post(ctx, "/tts", "application/json", payload, 96000*10)
	if err != nil {
		return err
	}
	if len(pcm)%2 != 0 {
		return errors.New("truncated TTS sample")
	}
	// Average six 48 kHz samples per output sample. Pad the final frame with silence.
	ticker := time.NewTicker(20 * time.Millisecond)
	defer ticker.Stop()
	for len(pcm) > 0 {
		frame := make([]byte, 320)
		for i := 0; i < len(frame) && len(pcm) > 0; i += 2 {
			sum, n := 0, min(6, len(pcm)/2)
			for range n {
				sum += int(int16(binary.LittleEndian.Uint16(pcm)))
				pcm = pcm[2:]
			}
			binary.LittleEndian.PutUint16(frame[i:], uint16(sum/n))
		}
		if err := send(frame); err != nil {
			return err
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
		}
	}
	return nil
}
