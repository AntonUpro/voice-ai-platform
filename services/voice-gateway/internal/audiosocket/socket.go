// Package audiosocket connects one Asterisk AudioSocket call to a session.
package audiosocket

import (
	"context"
	"encoding/binary"
	"errors"
	"io"
	"net"
	"time"
)

type Media struct {
	net.Conn
	uuid [16]byte
}

func Open(c net.Conn) (*Media, error) {
	var hello [3]byte
	if _, err := io.ReadFull(c, hello[:3]); err != nil {
		return nil, err
	}
	if hello[0] != 1 || binary.BigEndian.Uint16(hello[1:]) != 16 {
		return nil, errors.New("expected AudioSocket UUID")
	}
	m := &Media{Conn: c}
	if _, err := io.ReadFull(c, m.uuid[:]); err != nil {
		return nil, err
	}
	return m, nil
}

// ASR can fail while the subscriber is silent. Interrupt the blocked read
// before Listen returns, even if Run has not closed the transport yet.
func (m *Media) Read(ctx context.Context) ([]byte, error) {
	interrupted := make(chan struct{})
	stop := context.AfterFunc(ctx, func() {
		m.SetReadDeadline(time.Now())
		close(interrupted)
	})
	defer func() {
		if !stop() {
			<-interrupted
			m.SetReadDeadline(time.Time{})
		}
	}()
	b, err := m.read(ctx)
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	return b, err
}

func (m *Media) read(ctx context.Context) ([]byte, error) {
	var h [3]byte
	for ctx.Err() == nil {
		if _, err := io.ReadFull(m.Conn, h[:]); err != nil {
			return nil, err
		}
		n := int(binary.BigEndian.Uint16(h[1:]))
		switch {
		case h[0] == 0 && n == 0:
			return nil, io.EOF
		case h[0] == 3 && n == 1:
			if _, err := io.ReadFull(m.Conn, h[:1]); err != nil {
				return nil, err
			}
		case h[0] == 16 && n > 0 && n <= 3200 && n%2 == 0:
			b := make([]byte, n)
			_, err := io.ReadFull(m.Conn, b)
			return b, err
		default:
			return nil, errors.New("invalid AudioSocket frame")
		}
	}
	return nil, ctx.Err()
}

func (m *Media) Write(ctx context.Context, b []byte) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if len(b) != 320 {
		return errors.New("expected 20 ms of PCM16 at 8 kHz")
	}
	var frame [323]byte
	frame[0] = 16
	binary.BigEndian.PutUint16(frame[1:], uint16(len(b)))
	copy(frame[3:], b)
	if err := m.SetWriteDeadline(time.Now().Add(250 * time.Millisecond)); err != nil {
		return err
	}
	_, err := m.Conn.Write(frame[:])
	return err
}

// AudioSocket has no remote flush or playback receipts. Speak paces each
// frame and Run discards pending local frames on interruption.
func (m *Media) Clear(ctx context.Context) error { return ctx.Err() }
func (m *Media) Drain(ctx context.Context) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(200 * time.Millisecond):
		return nil
	}
}

// Asterisk 20.11 treats TCP EOF as an empty frame. Explicitly signal hangup
// before closing, even if the caller is still streaming RTP.
func (m *Media) Close() error {
	if err := m.SetWriteDeadline(time.Now().Add(250 * time.Millisecond)); err == nil {
		// The peer may already have hung up.
		_, _ = m.Conn.Write([]byte{0, 0, 0})
	}
	return m.Conn.Close()
}
