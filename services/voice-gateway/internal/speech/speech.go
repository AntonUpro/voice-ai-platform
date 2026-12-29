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
	"mime/multipart"
	"net/http"
	"strings"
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

func (c *Client) recognize(ctx context.Context, pcm []byte) (string, error) {
	// Repeat each telephone sample twice for Whisper's 16 kHz WAV input.
	wav := bytes.NewBufferString("RIFF")
	le := binary.LittleEndian
	binary.Write(wav, le, uint32(36+2*len(pcm)))
	wav.WriteString("WAVEfmt ")
	binary.Write(wav, le, uint32(16))
	binary.Write(wav, le, []uint16{1, 1})
	binary.Write(wav, le, []uint32{16000, 32000})
	binary.Write(wav, le, []uint16{2, 16})
	wav.WriteString("data")
	binary.Write(wav, le, uint32(2*len(pcm)))
	for len(pcm) > 0 {
		wav.Write(pcm[:2])
		wav.Write(pcm[:2])
		pcm = pcm[2:]
	}
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	file, err := writer.CreateFormFile("file", "speech.wav")
	if err != nil {
		return "", err
	}
	if _, err = file.Write(wav.Bytes()); err != nil {
		return "", err
	}
	if err = writer.Close(); err != nil {
		return "", err
	}
	b, err := c.post(ctx, "/stt", writer.FormDataContentType(), body.Bytes(), 8192)
	if err != nil {
		return "", err
	}
	var result struct{ Text string }
	if err = json.Unmarshal(b, &result); err != nil {
		return "", err
	}
	return strings.TrimSpace(result.Text), nil
}

func loud(frame []byte) bool {
	var energy int64
	for i := 0; i < len(frame); i += 2 {
		v := int64(int16(binary.LittleEndian.Uint16(frame[i:])))
		energy += v * v
	}
	return energy > int64(len(frame)/2)*400*400
}

// Detect sustained speech locally so interruption need not wait for Whisper.
func (c *Client) Listen(ctx context.Context, read session.Read, report session.Report) error {
	const size = 320
	var pending, utterance []byte
	var id uint64
	voiced, quiet := 0, 0
	active := false
	for {
		b, err := read(ctx)
		if err != nil {
			return err
		}
		pending = append(pending, b...)
		for len(pending) >= size {
			frame := pending[:size]
			pending = pending[size:]
			utterance = append(utterance, frame...)
			if loud(frame) {
				voiced++
				quiet = 0
			} else {
				quiet++
				voiced = 0
			}
			if !active {
				if len(utterance) > 10*size {
					utterance = utterance[size:]
				}
				if voiced < 3 {
					continue
				}
				active = true
				id++
				if err := report(session.Speech{ID: id}); err != nil {
					return err
				}
			}
			if quiet < 30 && len(utterance) < 400*size {
				continue
			}
			text, err := c.recognize(ctx, utterance)
			if err != nil {
				return err
			}
			if err := report(session.Speech{ID: id, Text: text, Final: true}); err != nil {
				return err
			}
			active = false
			voiced, quiet = 0, 0
			utterance = nil
		}
	}
}
