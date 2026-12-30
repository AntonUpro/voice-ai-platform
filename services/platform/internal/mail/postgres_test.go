package mail_test

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	mail "github.com/AntonUpro/voice-ai-platform/services/platform/internal/mail/application"
	"github.com/AntonUpro/voice-ai-platform/services/platform/internal/mail/domain"
	maildb "github.com/AntonUpro/voice-ai-platform/services/platform/internal/mail/repository/postgres"
	mailsmtp "github.com/AntonUpro/voice-ai-platform/services/platform/internal/mail/smtp"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Use a disposable database with migrations 001-006 and no pending jobs.
func TestPostgresMail(t *testing.T) {
	url := os.Getenv("MAIL_TEST_DATABASE_URL")
	if url == "" {
		t.Skip("requires disposable PostgreSQL")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	connect := func() *pgxpool.Pool {
		db, err := pgxpool.New(ctx, url)
		if err != nil {
			t.Fatal(err)
		}
		return db
	}
	db := connect()
	defer func() { db.Close() }()
	var role string
	if err := db.QueryRow(ctx, "SELECT current_user").Scan(&role); err != nil || role != "voice_app" {
		t.Fatal("use voice_app", err)
	}
	now := time.Now().UTC().Truncate(time.Microsecond)
	msg := domain.Message{To: rand.Text() + "@example.invalid", Subject: "Проверка очереди", Body: "synthetic-token"}
	var sender mail.Sender
	interval := time.Minute
	queue := func() *mail.Queue { return mail.New(maildb.New(db), sender, interval, func() time.Time { return now }) }

	if err := maildb.New(db).Check(ctx); err != nil {
		t.Fatal(err)
	}

	enqueue := func(m domain.Message, action domain.Action, want error) {
		t.Helper()
		err := pgx.BeginFunc(ctx, db, func(tx pgx.Tx) error { return queue().Enqueue(ctx, maildb.InTx(tx), action, m) })
		if !errors.Is(err, want) {
			t.Fatalf("enqueue: got %v want %v", err, want)
		}
	}
	process := func(want bool) {
		t.Helper()
		if got, err := queue().Process(ctx); err != nil || got != want {
			t.Fatalf("process: got %t want %t: %v", got, want, err)
		}
	}
	rollback := errors.New("rollback")
	err := pgx.BeginFunc(ctx, db, func(tx pgx.Tx) error {
		if err := queue().Enqueue(ctx, maildb.InTx(tx), domain.VerifyEmail, msg); err != nil {
			return err
		}
		process(false)
		return rollback
	})
	if !errors.Is(err, rollback) {
		t.Fatal(err)
	}
	process(false)
	// Two callers race for the same recipient/action after rollback.
	results := make(chan error, 2)
	for range 2 {
		go func() {
			results <- pgx.BeginFunc(ctx, db, func(tx pgx.Tx) error {
				return queue().Enqueue(ctx, maildb.InTx(tx), domain.VerifyEmail, msg)
			})
		}()
	}
	first, second := <-results, <-results
	if first != nil {
		first, second = second, first
	}
	if first != nil || !errors.Is(second, domain.ErrRateLimited) {
		t.Fatalf("concurrent enqueue: %v, %v", first, second)
	}
	var visible bool
	if err := db.QueryRow(ctx, "SELECT EXISTS (SELECT FROM mail_outbox)").Scan(&visible); err != nil || visible {
		t.Fatal("outbox exposed", err)
	}
	db.Close()
	db = connect()
	sender = sendFunc(func(context.Context, domain.Message) error { return errors.New("temporary") })

	process(true)
	process(false)
	now = now.Add(time.Second)
	started := make(chan struct{})
	release := make(chan struct{})
	sender = sendFunc(func(ctx context.Context, m domain.Message) error {
		if m != msg {
			return domain.ErrRejected
		}
		close(started)
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-release:
			return nil
		}
	})
	done := make(chan error, 1)
	go func() { _, err := queue().Process(ctx); done <- err }()
	select {
	case <-started:
	case err := <-done:
		t.Fatal("worker exited", err)
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	process(false)
	// An unrelated request can commit while the first SMTP response is blocked.
	other := msg
	other.To = "parallel-" + msg.To
	enqueue(other, domain.OwnershipTransfer, nil)
	var delivered domain.Message
	sender = sendFunc(func(_ context.Context, m domain.Message) error { delivered = m; return nil })
	process(true)
	if delivered != other {
		t.Fatal("second worker did not deliver the other message")
	}
	close(release)
	if err := <-done; err != nil {
		t.Fatal(err)
	}

	process(false)

	now = now.Add(59*time.Second - time.Microsecond)
	alias := msg
	alias.To = strings.ToUpper(msg.To)
	enqueue(alias, domain.VerifyEmail, domain.ErrRateLimited)
	enqueue(msg, domain.ResetPassword, nil)
	enqueue(domain.Message{To: "other-" + msg.To, Subject: msg.Subject, Body: msg.Body}, domain.VerifyEmail, nil)
	now = now.Add(time.Microsecond)
	enqueue(msg, domain.VerifyEmail, nil)
	sender = sendFunc(func(context.Context, domain.Message) error { return domain.ErrRejected })
	for range 3 {
		process(true)
	}
	process(false)
	interval = 2 * time.Second
	now = now.Add(2 * time.Second)
	enqueue(msg, domain.VerifyEmail, nil)

	workerCtx, stop := context.WithCancel(ctx)
	defer stop()
	var logs bytes.Buffer
	sender = sendFunc(func(ctx context.Context, m domain.Message) error {
		stop()
		<-ctx.Done()
		return errors.New(m.Body)
	})
	queue().Run(workerCtx, slog.New(slog.NewTextHandler(&logs, nil)))
	if ctx.Err() != nil || strings.Contains(logs.String(), msg.Body) {
		t.Fatal("worker shutdown or logging")
	}
	sender = sendFunc(func(context.Context, domain.Message) error { return nil })
	process(true)
	process(false)
	if os.Getenv("MAIL_TEST_MAILPIT") == "1" {
		checkMailpit(t, ctx, db, msg)
	}
}

func checkMailpit(t *testing.T, ctx context.Context, db *pgxpool.Pool, msg domain.Message) {
	t.Helper()
	port := func(key, def string) string {
		if v := os.Getenv(key); v != "" {
			return v
		}
		return def
	}
	msg.Subject = "Проверка Mailpit " + rand.Text()
	sender := mailsmtp.Sender{Address: "127.0.0.1:" + port("MAILPIT_SMTP_PORT", "1025"), From: "platform@example.invalid"}
	q := mail.New(maildb.New(db), sender, time.Minute, time.Now)
	if err := pgx.BeginFunc(ctx, db, func(tx pgx.Tx) error { return q.Enqueue(ctx, maildb.InTx(tx), domain.Invitation, msg) }); err != nil {
		t.Fatal(err)
	}
	if ok, err := q.Process(ctx); err != nil || !ok {
		t.Fatal("delivery", err)
	}
	endpoint := fmt.Sprintf("http://127.0.0.1:%s/api/v1/messages", port("MAILPIT_HTTP_PORT", "8025"))
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var list struct {
		Messages []struct{ Subject, Snippet string }
	}
	if err := json.NewDecoder(resp.Body).Decode(&list); err != nil {
		t.Fatal(err)
	}
	for _, m := range list.Messages {
		if m.Subject == msg.Subject && strings.Contains(m.Snippet, msg.Body) {
			return
		}
	}
	t.Fatal("message missing in Mailpit")
}

type sendFunc func(context.Context, domain.Message) error

func (f sendFunc) Send(ctx context.Context, m domain.Message) error { return f(ctx, m) }
