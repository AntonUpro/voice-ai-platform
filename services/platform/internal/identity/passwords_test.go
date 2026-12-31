package identity_test

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	app "github.com/AntonUpro/voice-ai-platform/services/platform/internal/identity/application"
	"github.com/AntonUpro/voice-ai-platform/services/platform/internal/identity/domain"
	mail "github.com/AntonUpro/voice-ai-platform/services/platform/internal/mail/application"
	message "github.com/AntonUpro/voice-ai-platform/services/platform/internal/mail/domain"
)

func TestPostgresPasswords(t *testing.T) {
	ctx := t.Context()
	now := time.Now().UTC().Truncate(time.Microsecond)
	admin, q, request, _ := identityHTTP(t, ctx, func() time.Time { return now })
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	email := strings.ToLower(rand.Text()) + "@example.invalid"
	unknown := "other-" + email
	const initial = " полярная ночь над рекой "
	const changed = " голубые цветы у озера "
	_, err := admin.Exec(ctx, "INSERT INTO users(name,email,password_hash,email_verified_at) VALUES ('Test',$1,$2,now())", email, domain.HashPassword(initial))
	check(err)
	expect := func(w *httptest.ResponseRecorder, code int) {
		t.Helper()
		if w.Code != code {
			t.Fatalf("HTTP %d, want %d", w.Code, code)
		}
	}
	post := func(path, body, session string) *httptest.ResponseRecorder {
		return request("POST", path, session, body, "")
	}
	login := func(password, agent string, code int) string {
		t.Helper()
		w := request("POST", "login", "", fmt.Sprintf(`{"email":%q,"password":%q}`, email, password), agent)
		expect(w, code)
		token := w.Header().Get("Grpc-Metadata-Session-Token")
		if code == 200 && token == "" {
			t.Fatal("no session")
		}
		return token
	}
	one := login(initial, "Linux Firefox/123", 200)
	two := login(initial, "Android Chrome/123", 200)
	change := func(session, current, next string) *httptest.ResponseRecorder {
		return post("change-password", fmt.Sprintf(`{"currentPassword":%q,"newPassword":%q}`, current, next), session)
	}
	expect(change("", initial, changed), 401)
	expect(change(one, "wrong", changed), 400)
	weak := []string{"short", strings.Repeat("я", 129), "correct horse battery staple"}
	for _, pw := range weak {
		expect(change(one, initial, pw), 400)
	}
	q.Store(0)
	expect(change(one, initial, changed), 200)
	t.Log("change password SQL", q.Load())
	login(initial, "", 401)
	login(changed, "", 200)
	ask := func(address string) *httptest.ResponseRecorder {
		return post("request-password-reset", fmt.Sprintf(`{"email":%q}`, address), "")
	}
	both := func(code int) {
		t.Helper()
		q.Store(0)
		known := ask(email)
		n := q.Load()
		other := ask(unknown)
		expect(known, code)
		expect(other, code)
		if known.Body.String() != other.Body.String() || n != q.Load()-n {
			t.Fatal("different recovery responses")
		}
		t.Log("request SQL known/unknown", n, q.Load()-n)
	}
	latest := func() string {
		t.Helper()
		var body string
		check(admin.QueryRow(ctx, "SELECT body FROM mail_outbox WHERE recipient=$1 ORDER BY created_at DESC LIMIT 1", email).Scan(&body))
		_, token, ok := strings.Cut(body, "https://example.invalid/reset-password#token=")
		if !ok || token == "" {
			t.Fatal("missing reset link")
		}
		return token
	}
	reset := func(token, password string) *httptest.ResponseRecorder {
		return post("reset-password", fmt.Sprintf(`{"token":%q,"newPassword":%q}`, token, password), "")
	}
	start := now
	both(200)
	first := latest()
	both(429)
	now = now.Add(time.Minute)
	both(200)
	second := latest()
	expect(reset(first, initial), 400)
	now = now.Add(30 * time.Minute)
	expect(reset(second, initial), 400)
	for range 3 {
		both(200)
		now = now.Add(time.Minute)
	}
	now = start.Add(time.Hour - time.Microsecond)
	both(429)
	expect(ask(" "+strings.ToUpper(email)+" "), 429)
	now = start.Add(time.Hour)
	// The oldest request just left the window. Only one concurrent request fits.
	for _, address := range []string{email, unknown} {
		codes := make(chan int, 2)
		for range 2 {
			go func() { codes <- ask(address).Code }()
		}
		a, b := <-codes, <-codes
		if !(a == 200 && b == 429 || a == 429 && b == 200) {
			t.Fatal(a, b)
		}
	}
	var knownJobs, otherJobs int
	check(admin.QueryRow(ctx, `SELECT count(*) FILTER(WHERE recipient=$1),count(*) FILTER(WHERE recipient=$2) FROM mail_outbox`, email, unknown).Scan(&knownJobs, &otherJobs))
	if knownJobs != 6 || otherJobs != 0 {
		t.Fatal(knownJobs, otherJobs)
	}
	token := latest()
	now = now.Add(30*time.Minute - time.Microsecond)
	for _, pw := range weak {
		expect(reset(token, pw), 400)
	}
	for _, session := range []string{one, two} {
		expect(request("GET", "profile", session, "", ""), 200)
	}
	type result struct {
		password string
		response *httptest.ResponseRecorder
	}
	results := make(chan result, 2)
	q.Store(0)
	for _, pw := range []string{"синий туман над долиной", "золотой песок на берегу"} {
		go func() { results <- result{pw, reset(token, pw)} }()
	}
	winner, loser := <-results, <-results
	t.Log("concurrent reset SQL", q.Load())
	if winner.response.Code != 200 {
		winner, loser = loser, winner
	}
	expect(winner.response, 200)
	expect(loser.response, 400)
	if winner.response.Header().Get("Grpc-Metadata-Session-Token") != "" || winner.response.Body.String() != "{}" {
		t.Fatal("unexpected reset response")
	}
	for _, session := range []string{one, two} {
		expect(request("GET", "profile", session, "", ""), 401)
	}
	expect(reset(token, initial), 400)
	login(changed, "", 401)
	login(loser.password, "", 401)
	login(winner.password, "", 200)
	var audit string
	check(admin.QueryRow(ctx, `SELECT json_agg(e)::text FROM session_events e JOIN users u ON u.id=e.user_id WHERE u.email=$1`, email).Scan(&audit))
	if strings.Count(audit, `"reset_password"`) != 1 || !strings.Contains(audit, `"change_password"`) {
		t.Fatal("missing or duplicate audit event")
	}
	for _, s := range []string{initial, changed, winner.password, loser.password, token, "#token=", "argon2id"} {
		if strings.Contains(audit, s) {
			t.Fatal("secret in audit")
		}
	}
}

type recoveryCapture struct {
	app.PasswordRepository
	link app.Verification
	body string
}

func (c *recoveryCapture) IssueReset(ctx context.Context, link app.Verification, now time.Time, limit int, enqueue func(mail.Writer) error) error {
	c.link = link
	return enqueue(func(_ context.Context, action message.Action, m message.Message, at, cutoff time.Time) error {
		if action != message.ResetPassword || m.To != link.Email || limit != 5 || !at.Equal(now) || !cutoff.Equal(now.Add(-time.Minute)) {
			return errors.New("unexpected reset message or limits")
		}
		c.body = m.Body
		return nil
	})
}

func TestPasswordResetLink(t *testing.T) {
	now := time.Now()
	clock := func() time.Time { return now }
	repo := new(recoveryCapture)
	service := app.Passwords{Repository: repo, Queue: mail.New(nil, nil, time.Minute, clock), Origin: "https://example.invalid", Now: clock, HourlyLimit: 5}
	if err := service.RequestPasswordReset(t.Context(), " User@Example.Invalid "); err != nil {
		t.Fatal(err)
	}
	_, token, ok := strings.Cut(repo.body, "https://example.invalid/reset-password#token=")
	if !ok || token == "" || repo.link.Digest != sha256.Sum256([]byte(token)) || repo.link.Email != "user@example.invalid" || !repo.link.Expires.Equal(now.Add(30*time.Minute)) {
		t.Fatal("invalid link")
	}
	if err := service.ResetPassword(t.Context(), token, "short"); !errors.Is(err, domain.ErrPassword) {
		t.Fatal(err)
	}
}
