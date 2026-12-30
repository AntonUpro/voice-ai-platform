package smtp

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"mime"
	"mime/quotedprintable"
	"net"
	"net/smtp"
	"net/textproto"
	"strconv"
	"strings"
	"time"

	"github.com/AntonUpro/voice-ai-platform/services/platform/internal/mail/domain"
)

var errUnavailable = errors.New("SMTP unavailable")

type Sender struct {
	Address, From, Username, Password string
	StartTLS                          bool
}

func (s Sender) Validate() error {
	host, port, err := net.SplitHostPort(s.Address)
	n, portErr := strconv.ParseUint(port, 10, 16)
	if err != nil || host == "" || portErr != nil || n == 0 || !domain.ValidAddress(s.From) {
		return errors.New("invalid SMTP address or sender")
	}
	if (s.Username == "") != (s.Password == "") || s.Username != "" && !s.StartTLS {
		return errors.New("SMTP credentials require username, password and STARTTLS")
	}
	return nil
}

func (s Sender) Send(ctx context.Context, m domain.Message) error {
	if err := s.Validate(); err != nil {
		return err
	}
	if !domain.ValidAddress(m.To) || strings.ContainsAny(m.Subject, "\r\n") {
		return domain.ErrRejected
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	conn, err := (&net.Dialer{}).DialContext(ctx, "tcp", s.Address)
	if err != nil {
		return errUnavailable
	}
	defer conn.Close()
	stop := context.AfterFunc(ctx, func() { conn.Close() })
	defer stop()
	deadline, _ := ctx.Deadline()
	if conn.SetDeadline(deadline) != nil {
		return errUnavailable
	}
	host, _, _ := net.SplitHostPort(s.Address)
	client, err := smtp.NewClient(conn, host)
	if err != nil {
		return errUnavailable
	}
	if s.StartTLS {
		if err := client.StartTLS(&tls.Config{ServerName: host, MinVersion: tls.VersionTLS12}); err != nil {
			return errUnavailable
		}
	}
	if s.Username != "" {
		if err := client.Auth(smtp.PlainAuth("", s.Username, s.Password, host)); err != nil {
			return errUnavailable
		}
	}
	if err := client.Mail(s.From); err != nil {
		return errUnavailable
	}
	if err := client.Rcpt(m.To); err != nil {
		return deliveryError(err)
	}
	w, err := client.Data()
	if err != nil {
		return deliveryError(err)
	}
	if _, err := fmt.Fprintf(w, "From: %s\r\nTo: %s\r\nDate: %s\r\nSubject: %s\r\nMIME-Version: 1.0\r\nContent-Type: text/plain; charset=UTF-8\r\nContent-Transfer-Encoding: quoted-printable\r\n\r\n",
		s.From, m.To, time.Now().Format(time.RFC1123Z), mime.QEncoding.Encode("UTF-8", m.Subject)); err != nil {
		return errUnavailable
	}
	body := quotedprintable.NewWriter(w)
	if _, err := body.Write([]byte(m.Body)); err != nil {
		return errUnavailable
	}
	if body.Close() != nil {
		return errUnavailable
	}
	if err := w.Close(); err != nil {
		return deliveryError(err)
	}
	// Closing the connection after DATA acceptance cannot undo delivery.
	return nil
}

func deliveryError(err error) error {
	var reply *textproto.Error
	if errors.As(err, &reply) && reply.Code >= 500 && reply.Code < 600 {
		return domain.ErrRejected
	}
	return errUnavailable
}
