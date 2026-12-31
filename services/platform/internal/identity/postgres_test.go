package identity_test

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"net/netip"
	"os"
	"strings"
	"testing"
	"time"

	app "github.com/AntonUpro/voice-ai-platform/services/platform/internal/identity/application"
	"github.com/AntonUpro/voice-ai-platform/services/platform/internal/identity/repository/postgres"
	mail "github.com/AntonUpro/voice-ai-platform/services/platform/internal/mail/application"
	message "github.com/AntonUpro/voice-ai-platform/services/platform/internal/mail/domain"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/crypto/argon2"
)

type rollback struct{ app.RegistrationRepository }

var errRollback = errors.New("rollback after enqueue")

func (r rollback) Issue(ctx context.Context, a *app.Account, v app.Verification, enqueue func(mail.Writer) error) error {
	return r.RegistrationRepository.Issue(ctx, a, v, func(w mail.Writer) error {
		if err := enqueue(w); err != nil {
			return err
		}
		return errRollback
	})
}

func TestPostgresRegistration(t *testing.T) {
	url := os.Getenv("IDENTITY_TEST_DATABASE_URL")
	if url == "" {
		t.Skip("requires disposable PostgreSQL with migrations 001–007")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	admin, err := pgxpool.New(ctx, url)
	check(err)
	defer admin.Close()
	cfg := admin.Config()
	cfg.ConnConfig.User = "voice_app"
	db, err := pgxpool.NewWithConfig(ctx, cfg)
	check(err)
	defer db.Close()
	repo := postgres.Registrations{DB: db}
	check(repo.Check(ctx))
	var addr [16]byte
	rand.Read(addr[:])
	ip := netip.AddrFrom16(addr)
	now := time.Now().UTC().Truncate(time.Microsecond)
	clock := func() time.Time { return now }
	s := app.Registration{Repository: repo, Queue: mail.New(nil, nil, time.Minute, clock), Origin: "https://example.invalid", HourlyLimit: 10, Now: clock}
	email := strings.ToLower(rand.Text()) + "@example.invalid"
	password := func(name string) string { return " снегопад на закате " + name }
	s.Repository = rollback{repo}
	if err := s.Register(ctx, ip, "Rollback", email, password("Rollback")); !errors.Is(err, errRollback) {
		t.Fatal(err)
	}
	s.Repository = repo
	counts := func(users, jobs int) {
		t.Helper()
		var u, m int
		check(admin.QueryRow(ctx, `SELECT (SELECT count(*) FROM users WHERE email=$1),(SELECT count(*) FROM mail_outbox WHERE recipient=$1)`, email).Scan(&u, &m))
		if u != users || m != jobs {
			t.Fatalf("users=%d jobs=%d", u, m)
		}
	}
	counts(0, 0)
	results := make(chan error, 2)
	go func() { results <- s.Register(ctx, ip, "One", email, password("One")) }()
	go func() { results <- s.Register(ctx, ip, "Two", strings.ToUpper(email), password("Two")) }()
	check(<-results)
	check(<-results)
	counts(1, 1)
	var id, name, hash string
	check(admin.QueryRow(ctx, "SELECT id::text,name,password_hash FROM users WHERE email=$1", email).Scan(&id, &name, &hash))
	parts := strings.Split(hash, "$")
	if len(parts) != 6 || parts[1] != "argon2id" || parts[3] != "m=65536,t=3,p=1" {
		t.Fatal("unexpected password encoding")
	}
	salt, err := base64.RawStdEncoding.DecodeString(parts[4])
	check(err)
	if base64.RawStdEncoding.EncodeToString(argon2.IDKey([]byte(password(name)), salt, 3, 65536, 1, 32)) != parts[5] {
		t.Fatal("password overwritten")
	}
	profiles := postgres.NewProfileRepository(db)
	if _, err := app.Self(ctx, profiles, id); !errors.Is(err, app.ErrProfileNotFound) {
		t.Fatal("pending profile visible", err)
	}
	token := func() string {
		var body string
		check(admin.QueryRow(ctx, "SELECT body FROM mail_outbox WHERE recipient=$1 ORDER BY created_at DESC LIMIT 1", email).Scan(&body))
		_, value, ok := strings.Cut(body, "#token=")
		if !ok {
			t.Fatal("missing token")
		}
		return value
	}
	first := token()
	if err := s.ResendVerification(ctx, email); !errors.Is(err, message.ErrRateLimited) {
		t.Fatal("expected resend limit", err)
	}
	now = now.Add(time.Minute)
	check(s.ResendVerification(ctx, email))
	counts(1, 2)
	invalid := func(value string) {
		t.Helper()
		if err := s.VerifyEmail(ctx, value); !errors.Is(err, app.ErrVerification) {
			t.Fatal("expected invalid token", err)
		}
	}
	invalid(first)
	now = now.Add(24 * time.Hour)
	invalid(token())
	check(s.ResendVerification(ctx, email))
	last := token()
	now = now.Add(24*time.Hour - time.Microsecond)
	for range 2 {
		go func() { results <- s.VerifyEmail(ctx, last) }()
	}
	a, b := <-results, <-results
	if a != nil {
		a, b = b, a
	}
	check(a)
	if !errors.Is(b, app.ErrVerification) {
		t.Fatal("expected single use", b)
	}
	profile, err := app.Self(ctx, profiles, id)
	check(err)
	if profile.Name != name || len(profile.Memberships) != 0 {
		t.Fatal("unexpected profile")
	}
	check(s.ResendVerification(ctx, email))
	counts(1, 3)
	var events int
	check(admin.QueryRow(ctx, "SELECT count(*) FROM registration_events WHERE user_id=$1", id).Scan(&events))
	if events != 4 {
		t.Fatalf("events=%d", events)
	}

	post := httpPost(t, &s, netip.AddrPortFrom(ip, 5000).String())
	body := `{"name":"Duplicate","email":"` + email + `","password":"другая парольная фраза"}`
	for range 10 {
		post("register", body, 200)
	}
	now = now.Add(time.Hour - time.Microsecond)
	post("register", body, 429)
	now = now.Add(time.Microsecond)
	post("register", body, 200)
	counts(1, 3)
	var unchanged bool
	check(admin.QueryRow(ctx, "SELECT password_hash=$1 AND name=$2 FROM users WHERE id=$3", hash, name, id).Scan(&unchanged))
	if !unchanged {
		t.Fatal("duplicate registration changed account")
	}
}
