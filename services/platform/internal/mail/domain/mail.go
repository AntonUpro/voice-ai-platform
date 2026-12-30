package domain

import (
	"errors"
	"net/mail"
	"strings"
	"time"
)

type Action string

const (
	VerifyEmail       Action = "verify_email"
	ResetPassword     Action = "reset_password"
	Invitation        Action = "invitation"
	OwnershipTransfer Action = "ownership_transfer"
)

var ErrRateLimited = errors.New("mail request rate limited")

type Message struct{ To, Subject, Body string }

var ErrRejected = errors.New("mail rejected")

func ValidAddress(s string) bool {
	addr, err := mail.ParseAddress(s)
	return err == nil && addr.Address == s && !strings.ContainsAny(s, "\r\n")
}

func (m Message) Validate(action Action) error {
	switch action {
	case VerifyEmail, ResetPassword, Invitation, OwnershipTransfer:
	default:
		return errors.New("invalid mail action")
	}

	if !ValidAddress(m.To) || m.Subject == "" || strings.ContainsAny(m.Subject, "\r\n") || m.Body == "" {
		return errors.New("invalid mail message")
	}

	return nil
}

type Delivery struct {
	Sent       bool
	RetryAfter time.Duration
}

func Outcome(err error, attempts int) Delivery {
	switch {
	case err == nil:
		return Delivery{Sent: true}
	case errors.Is(err, ErrRejected):
		return Delivery{}
	default:
		return Delivery{RetryAfter: time.Second << min(attempts, 9)}
	}
}
