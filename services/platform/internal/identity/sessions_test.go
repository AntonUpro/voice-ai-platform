package identity_test

import (
	"context"
	"crypto/rand"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	pb "github.com/AntonUpro/voice-ai-platform/proto/gen/go/platform/v1"
	app "github.com/AntonUpro/voice-ai-platform/services/platform/internal/identity/application"
	"github.com/AntonUpro/voice-ai-platform/services/platform/internal/identity/domain"
	"github.com/AntonUpro/voice-ai-platform/services/platform/internal/identity/repository/postgres"
	transport "github.com/AntonUpro/voice-ai-platform/services/platform/internal/identity/transport/grpc"
	mail "github.com/AntonUpro/voice-ai-platform/services/platform/internal/mail/application"
	"github.com/grpc-ecosystem/grpc-gateway/v2/runtime"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/grpc/metadata"
	"google.golang.org/protobuf/encoding/protojson"
)

type queryCount struct{ atomic.Int64 }

func (q *queryCount) TraceQueryStart(ctx context.Context, _ *pgx.Conn, d pgx.TraceQueryStartData) context.Context {
	if d.SQL != "begin" && d.SQL != "commit" && d.SQL != "rollback" {
		q.Add(1)
	}
	return ctx
}
func (*queryCount) TraceQueryEnd(context.Context, *pgx.Conn, pgx.TraceQueryEndData) {}

type identityRequest func(method, path, token, body, agent string) *httptest.ResponseRecorder

func identityHTTP(t *testing.T, ctx context.Context, clock func() time.Time) (*pgxpool.Pool, *queryCount, identityRequest, *transport.Server) {
	url := os.Getenv("IDENTITY_TEST_DATABASE_URL")
	if url == "" {
		t.Skip("requires disposable PostgreSQL with migrations 001–013")
	}

	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	admin, err := pgxpool.New(ctx, url)
	check(err)
	t.Cleanup(admin.Close)
	cfg := admin.Config()
	cfg.ConnConfig.User = "voice_app"
	q := new(queryCount)
	cfg.ConnConfig.Tracer = q
	db, err := pgxpool.NewWithConfig(ctx, cfg)
	check(err)
	t.Cleanup(db.Close)
	repo := postgres.Sessions{DB: db}
	check(repo.Check(ctx))
	s := &app.Sessions{Repository: repo, Limit: 10, Window: 15 * time.Minute, Now: clock}
	list, err := domain.ReadBlocklist(strings.NewReader(""))
	check(err)
	passwords := &app.Passwords{Repository: repo, Sessions: s, Now: clock, Queue: mail.New(nil, nil, time.Minute, clock), HourlyLimit: 5, Origin: "https://example.invalid", Blocklist: list}
	mux := runtime.NewServeMux(runtime.WithMetadata(func(_ context.Context, r *http.Request) metadata.MD {
		md := metadata.Pairs("client-agent", r.UserAgent())
		if c, err := r.Cookie("__Host-session"); err == nil {
			md.Set("session-token", c.Value)
		}
		return md
	}))
	staff := &app.Staff{Sessions: s, Queue: passwords.Queue, Origin: passwords.Origin, DailyLimit: 50}
	server := &transport.Server{Sessions: s, Passwords: passwords, Staff: staff}
	check(pb.RegisterIdentityServiceHandlerServer(ctx, mux, server))
	request := func(method, path, token, body, agent string) *httptest.ResponseRecorder {
		if !strings.HasPrefix(path, "/") {
			path = "/identity/" + path
		}
		r := httptest.NewRequestWithContext(ctx, method, "/api/v1"+path, strings.NewReader(body))
		if token != "" {
			r.AddCookie(&http.Cookie{Name: "__Host-session", Value: token})
		}
		r.Header.Set("User-Agent", agent)
		r.Header.Set("Grpc-Metadata-User-Id", "123")
		r.Header.Set("Grpc-Metadata-Role", "owner")
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		return w
	}
	return admin, q, request, server
}

func TestPostgresSessions(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()
	now := time.Now().UTC().Truncate(time.Microsecond)
	admin, q, request, _ := identityHTTP(t, ctx, func() time.Time { return now })
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	expect := func(w *httptest.ResponseRecorder, code int) {
		t.Helper()
		if w.Code != code {
			t.Fatalf("got %d want %d: %s", w.Code, code, w.Body)
		}
	}
	email := strings.ToLower(rand.Text()) + "@example.invalid"
	other := "other-" + email
	const password = " свеча на подоконнике "
	_, err := admin.Exec(ctx, `INSERT INTO users(name,email,password_hash,email_verified_at) VALUES ('First',$1,$3,NULL),('Other',$2,$3,now())`, email, other, domain.HashPassword(password))
	check(err)
	login := func(addr, pw, agent string) *httptest.ResponseRecorder {
		return request("POST", "login", "", fmt.Sprintf(`{"email":%q,"password":%q}`, addr, pw), agent)
	}
	enter := func(addr, agent string) string {
		t.Helper()
		w := login(addr, password, agent)
		expect(w, 200)
		token := w.Header().Get("Grpc-Metadata-Session-Token")
		if token == "" || strings.Contains(w.Body.String(), token) {
			t.Fatal("missing or exposed token")
		}
		return token
	}
	expect(login(email, password, ""), 401)
	_, err = admin.Exec(ctx, "UPDATE users SET email_verified_at=now() WHERE email=$1", email)
	check(err)
	now = now.Add(15 * time.Minute)
	results := make(chan int, 12)
	for range 12 {
		go func() { results <- login(" "+strings.ToUpper(email), "wrong", "").Code }()
	}
	counts := map[int]int{}
	for range 12 {
		counts[<-results]++
	}
	if counts[401] != 10 || counts[429] != 2 {
		t.Fatal(counts)
	}
	outsider := enter(other, "Linux Firefox/123")
	now = now.Add(15*time.Minute - time.Microsecond)
	expect(login(email, password, ""), 429)
	now = now.Add(time.Microsecond)
	q.Store(0)
	one := enter(email, "Linux Firefox/123")
	t.Log("login SQL", q.Load())
	now = now.Add(time.Second)
	two := enter(email, "Android Chrome/123 Safari/123")
	profile := func(token string, code int) string {
		t.Helper()
		w := request("GET", "profile", token, "", "")
		expect(w, code)
		return w.Body.String()
	}
	profile("", 401)
	q.Store(0)
	profile(one, 200)
	t.Log("profile SQL", q.Load())
	expect(request("PATCH", "profile", one, `{"name":"  Анна  "}`, ""), 200)
	body := profile(two, 200)
	if !strings.Contains(body, "Анна") || !strings.Contains(body, email) || strings.Contains(profile(outsider, 200), "Анна") {
		t.Fatal(body)
	}
	list := func(token string) []*pb.UserSession {
		t.Helper()
		w := request("GET", "sessions", token, "", "")
		expect(w, 200)
		var data pb.ListSessionsResponse
		check(protojson.Unmarshal(w.Body.Bytes(), &data))
		return data.Sessions
	}
	foreign := list(outsider)
	if len(foreign) != 1 {
		t.Fatal(foreign)
	}
	q.Store(0)
	sessions := list(one)
	if n := q.Load(); n != 4 {
		t.Fatalf("list SQL=%d", n)
	}
	if len(sessions) != 2 {
		t.Fatal(sessions)
	}
	current, remote := sessions[0], sessions[1]
	if !current.Current {
		current, remote = remote, current
	}
	if !current.Current || remote.Current || current.Browser != "Firefox" || remote.Browser != "Chrome" || remote.Device != "Android" || !current.LastActiveAt.AsTime().Equal(now) {
		t.Fatal(sessions)
	}
	profile(current.Id, 401)
	revoke := func(id string) int { return request(http.MethodDelete, "sessions/"+id, one, "", "").Code }
	if revoke(foreign[0].Id) != 404 {
		t.Fatal("revoked another user's session")
	}
	profile(outsider, 200)
	for range 2 {
		go func() { results <- revoke(remote.Id) }()
	}
	a, b := <-results, <-results
	if !(a == 200 && b == 404 || a == 404 && b == 200) {
		t.Fatal(a, b)
	}
	profile(two, 401)
	profile(one, 200)
	two = enter(email, "iPhone Safari/123")
	expect(request("POST", "logout", two, "", ""), 200)
	profile(two, 401)
	two = enter(email, "")
	expect(request("POST", "logout-all", one, "", ""), 200)
	profile(one, 401)
	profile(two, 401)
	profile(outsider, 200)
	self := enter(email, "")
	own := list(self)
	if len(own) != 1 || !own[0].Current {
		t.Fatal(own)
	}
	w := request("DELETE", "sessions/"+own[0].Id, self, "", "")
	expect(w, 200)
	if w.Header().Get("Grpc-Metadata-Clear-Session") != "1" {
		t.Fatal("missing cookie removal")
	}
	profile(self, 401)
	start := now
	idle := enter(email, "")
	active := enter(email, "")
	now = start.Add(24*time.Hour - time.Microsecond)
	profile(active, 200)
	now = start.Add(24 * time.Hour)
	profile(idle, 401)
	if len(list(active)) != 1 {
		t.Fatal("expired session listed")
	}
	for now.Before(start.Add(30*24*time.Hour - time.Microsecond)) {
		now = now.Add(12 * time.Hour)
		if !now.Before(start.Add(30 * 24 * time.Hour)) {
			now = start.Add(30*24*time.Hour - time.Microsecond)
		}
		profile(active, 200)
	}
	now = start.Add(30 * 24 * time.Hour)
	profile(active, 401)
}
