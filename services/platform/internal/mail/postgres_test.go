package mail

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
	msg := Message{rand.Text() + "@example.invalid", "Проверка очереди", "synthetic-token"}
	q := New(db, nil, time.Minute)
	if err := q.Check(ctx); err != nil {
		t.Fatal(err)
	}
	q.now = func() time.Time { return now }
	enqueue := func(m Message, action Action, want error) {
		t.Helper()
		err := pgx.BeginFunc(ctx, db, func(tx pgx.Tx) error { return q.Enqueue(ctx, tx, action, m) })
		if !errors.Is(err, want) {
			t.Fatalf("enqueue: got %v want %v", err, want)
		}
	}
	process := func(want bool) {
		t.Helper()
		if got, err := q.process(ctx); err != nil || got != want {
			t.Fatalf("process: got %t want %t: %v", got, want, err)
		}
	}
	rollback := errors.New("rollback")
	err := pgx.BeginFunc(ctx, db, func(tx pgx.Tx) error {
		if err := q.Enqueue(ctx, tx, VerifyEmail, msg); err != nil {
			return err
		}
		process(false)
		return rollback
	})
	if !errors.Is(err, rollback) {
		t.Fatal(err)
	}
	process(false)
	enqueue(msg, VerifyEmail, nil)
	var visible bool
	if err := db.QueryRow(ctx, "SELECT EXISTS (SELECT FROM mail_outbox)").Scan(&visible); err != nil || visible {
		t.Fatal("outbox exposed", err)
	}
	db.Close()
	db = connect()
	q = New(db, sendFunc(func(context.Context, Message) error { return errUnavailable }), time.Minute)
	q.now = func() time.Time { return now }
	process(true)
	process(false)
	now = now.Add(time.Second)
	started := make(chan struct{})
	release := make(chan struct{})
	q.sender = sendFunc(func(ctx context.Context, m Message) error {
		if m != msg {
			return errRejected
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
	go func() { _, err := q.process(ctx); done <- err }()
	select {
	case <-started:
	case err := <-done:
		t.Fatal("worker exited", err)
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	process(false)
	// An unrelated request can commit while the first SMTP response is blocked.
	enqueue(msg, OwnershipTransfer, nil)
	close(release)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	q.sender = sendFunc(func(context.Context, Message) error { return nil })
	process(true)
	process(false)

	now = now.Add(59*time.Second - time.Microsecond)
	alias := msg
	alias.To = strings.ToUpper(msg.To)
	enqueue(alias, VerifyEmail, ErrRateLimited)
	enqueue(msg, ResetPassword, nil)
	enqueue(Message{"other-" + msg.To, msg.Subject, msg.Body}, VerifyEmail, nil)
	now = now.Add(time.Microsecond)
	enqueue(msg, VerifyEmail, nil)
	q.sender = sendFunc(func(context.Context, Message) error { return errRejected })
	for range 3 {
		process(true)
	}
	process(false)
	q.interval = 2 * time.Second
	now = now.Add(2 * time.Second)
	enqueue(msg, VerifyEmail, nil)

	workerCtx, stop := context.WithCancel(ctx)
	defer stop()
	var logs bytes.Buffer
	q.sender = sendFunc(func(ctx context.Context, m Message) error {
		stop()
		<-ctx.Done()
		return errors.New(m.Body)
	})
	q.Run(workerCtx, slog.New(slog.NewTextHandler(&logs, nil)))
	if ctx.Err() != nil || strings.Contains(logs.String(), msg.Body) {
		t.Fatal("worker shutdown or logging")
	}
	q.sender = sendFunc(func(context.Context, Message) error { return nil })
	process(true)
	process(false)
	if os.Getenv("MAIL_TEST_MAILPIT") == "1" {
		checkMailpit(t, ctx, q, msg)
	}
}

func checkMailpit(t *testing.T, ctx context.Context, q *Queue, msg Message) {
	t.Helper()
	port := func(key, def string) string {
		if v := os.Getenv(key); v != "" {
			return v
		}
		return def
	}
	msg.Subject = "Проверка Mailpit " + rand.Text()
	q.sender = SMTP{Address: "127.0.0.1:" + port("MAILPIT_SMTP_PORT", "1025"), From: "platform@example.invalid"}
	if err := pgx.BeginFunc(ctx, q.db, func(tx pgx.Tx) error { return q.Enqueue(ctx, tx, Invitation, msg) }); err != nil {
		t.Fatal(err)
	}
	if ok, err := q.process(ctx); err != nil || !ok {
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
