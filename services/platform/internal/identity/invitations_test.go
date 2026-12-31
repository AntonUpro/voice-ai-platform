package identity_test

import (
	"crypto/rand"
	"fmt"
	"net/http/httptest"
	"net/netip"
	"slices"
	"strings"
	"testing"
	"time"

	pb "github.com/AntonUpro/voice-ai-platform/proto/gen/go/platform/v1"
	app "github.com/AntonUpro/voice-ai-platform/services/platform/internal/identity/application"
	"github.com/AntonUpro/voice-ai-platform/services/platform/internal/identity/domain"
	"github.com/AntonUpro/voice-ai-platform/services/platform/internal/identity/repository/postgres"
	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
)

type staffFixture struct {
	t              *testing.T
	db             *pgxpool.Pool
	q              *queryCount
	request        identityRequest
	staff          *app.Staff
	now            time.Time
	password, hash string
}

type employee struct{ id, email, session string }

func staffSetup(t *testing.T) *staffFixture {
	f := &staffFixture{t: t, now: time.Now().UTC().Truncate(time.Microsecond), password: rand.Text()}
	db, q, request, server := identityHTTP(t, t.Context(), func() time.Time { return f.now })
	f.db, f.q, f.request, f.staff = db, q, request, server.Staff
	f.hash = domain.HashPassword(f.password)
	return f
}

func (f *staffFixture) check(err error) {
	f.t.Helper()
	if err != nil {
		f.t.Fatal(err)
	}
}

func (f *staffFixture) expect(w *httptest.ResponseRecorder, code int, out proto.Message) {
	f.t.Helper()
	if w.Code != code {
		f.t.Fatalf("got %d, want %d: %s", w.Code, code, w.Body)
	}
	if out != nil {
		f.check(protojson.Unmarshal(w.Body.Bytes(), out))
	}
}

func address() string { return strings.ToLower(rand.Text()) + "@example.invalid" }

func (f *staffFixture) login(email string) string {
	w := f.request("POST", "login", "", fmt.Sprintf(`{"email":%q,"password":%q}`, email, f.password), "")
	f.expect(w, 200, nil)
	return w.Header().Get("Grpc-Metadata-Session-Token")
}

func (f *staffFixture) account() employee {
	u := employee{email: address()}
	f.check(f.db.QueryRow(f.t.Context(), "INSERT INTO users(name,email,password_hash,email_verified_at) VALUES ('Test',$1,$2,now()) RETURNING id::text", u.email, f.hash).Scan(&u.id))
	u.session = f.login(u.email)
	return u
}

func (f *staffFixture) org(u employee) string {
	var out pb.CreateOrganizationResponse
	f.expect(f.request("POST", "/organizations", u.session, `{"name":"Test"}`, ""), 200, &out)
	return "/organizations/" + out.Organization.Id
}

func (f *staffFixture) invite(org string, u employee, email, role string, code int) string {
	f.t.Helper()
	w := f.request("POST", org+"/invitations", u.session, fmt.Sprintf(`{"email":%q,"role":%q}`, email, role), "")
	if code != 200 {
		f.expect(w, code, nil)
		return ""
	}
	var out pb.CreateInvitationResponse
	f.expect(w, 200, &out)
	if out.Invitation.Role != role || out.Invitation.Email != strings.ToLower(email) || !out.Invitation.ExpiresAt.AsTime().Equal(f.now.Add(7*24*time.Hour)) {
		f.t.Fatal(out.Invitation)
	}
	return out.Invitation.Id
}

func (f *staffFixture) link(email, subject string) string {
	var body string
	f.check(f.db.QueryRow(f.t.Context(), "SELECT body FROM mail_outbox WHERE recipient=$1 AND subject=$2 ORDER BY created_at DESC LIMIT 1", email, subject).Scan(&body))
	_, token, ok := strings.Cut(body, "token=")
	if !ok || token == "" {
		f.t.Fatal("missing link")
	}
	return token
}

func (f *staffFixture) accept(org string, u employee, key string, code int) {
	f.t.Helper()
	f.expect(f.request("POST", org+"/invitations/accept", u.session, fmt.Sprintf(`{"invitationId":%q}`, key), ""), code, nil)
}

func TestPostgresInvitations(t *testing.T) {
	f := staffSetup(t)
	ctx := t.Context()
	owner, user := f.account(), f.account()
	a, b := f.org(owner), f.org(owner)
	const subject = "Приглашение в организацию"
	f.invite(a, owner, "bad", "viewer", 400)
	f.invite(a, owner, user.email, "owner", 403)
	key := f.invite(a, owner, strings.ToUpper(user.email), "admin", 200)
	f.invite(a, owner, user.email, "viewer", 409)
	f.expect(f.request("GET", a, user.session, "", ""), 404, nil)
	f.expect(f.request("DELETE", b+"/invitations/"+key, owner.session, "", ""), 404, nil)
	f.accept(b, user, key, 404)
	old := f.link(user.email, subject)
	resend := func() *httptest.ResponseRecorder {
		return f.request("POST", a+"/invitations/"+key+"/resend", owner.session, "", "")
	}
	f.expect(resend(), 429, nil)
	var inbox pb.ListIncomingInvitationsResponse
	f.q.Store(0)
	f.expect(f.request("GET", "invitations", user.session, "", ""), 200, &inbox)
	if f.q.Load() != 4 || len(inbox.Invitations) != 1 || inbox.Invitations[0].Id != key {
		t.Fatal("resend rollback or inbox query count", f.q.Load(), &inbox)
	}
	f.now = f.now.Add(time.Minute)
	var out pb.ResendInvitationResponse
	f.expect(resend(), 200, &out)
	f.accept(a, user, key, 404)
	accept := func(session, token string) int {
		return f.request("POST", a+"/invitations/accept", session, fmt.Sprintf(`{"token":%q}`, token), "").Code
	}
	fresh := f.link(user.email, subject)
	if accept(user.session, old) != 404 || accept(owner.session, fresh) != 404 || accept("", fresh) != 401 {
		t.Fatal("invalid acceptance")
	}
	second := f.login(user.email)
	codes := make(chan int, 2)
	for _, session := range []string{user.session, second} {
		go func() { codes <- accept(session, fresh) }()
	}
	got := []int{<-codes, <-codes}
	slices.Sort(got)
	if !slices.Equal(got, []int{200, 404}) {
		t.Fatal(got)
	}
	f.invite(a, owner, user.email, "viewer", 409)
	var n int
	f.check(f.db.QueryRow(ctx, "SELECT count(*) FROM organization_events WHERE action='accept_invitation' AND object_id=$1 AND success AND actor_id=$2", out.Invitation.Id, user.id).Scan(&n))
	if n != 1 {
		t.Fatal(n)
	}
	f.now = f.now.Add(time.Minute)
	revoked := f.invite(b, owner, user.email, "viewer", 200)
	f.expect(f.request("DELETE", b+"/invitations/"+revoked, owner.session, "", ""), 200, nil)
	f.accept(b, user, revoked, 404)
	f.now = f.now.Add(time.Minute)
	expired := f.invite(b, owner, user.email, "viewer", 200)
	f.now = f.now.Add(7 * 24 * time.Hour)
	user.session = f.login(user.email)
	owner.session = f.login(owner.email)
	f.accept(b, user, expired, 404)
	f.invite(b, owner, user.email, "operator", 200)
}

func TestPostgresInvitationsNewAccount(t *testing.T) {
	f := staffSetup(t)
	owner := f.account()
	org := f.org(owner)
	email := address()
	key := f.invite(org, owner, email, "viewer", 200)
	repo := f.staff.Sessions.Repository.(postgres.Sessions)
	reg := app.Registration{Repository: postgres.Registrations{DB: repo.DB}, Queue: f.staff.Queue, Now: f.staff.Sessions.Now, Origin: f.staff.Origin, HourlyLimit: 10}
	var ip [16]byte
	rand.Read(ip[:])
	f.check(reg.Register(t.Context(), netip.AddrFrom16(ip), "New", email, f.password))
	f.expect(f.request("POST", "login", "", fmt.Sprintf(`{"email":%q,"password":%q}`, email, f.password), ""), 401, nil)
	f.check(reg.VerifyEmail(t.Context(), f.link(email, "Подтверждение email")))
	u := employee{session: f.login(email)}
	f.accept(org, u, key, 200)
	f.expect(f.request("GET", org, u.session, "", ""), 200, nil)
}

func TestPostgresInvitationsManagement(t *testing.T) {
	f := staffSetup(t)
	owner, admin, staff, recipient := f.account(), f.account(), f.account(), f.account()
	a, b := f.org(owner), f.org(admin)
	role := func(actor, target employee, next string, code int) {
		t.Helper()
		f.expect(f.request("PATCH", a+"/members/"+target.id, actor.session, fmt.Sprintf(`{"role":%q}`, next), ""), code, nil)
	}
	remove := func(actor, target employee, code int) {
		t.Helper()
		f.expect(f.request("DELETE", a+"/members/"+target.id, actor.session, "", ""), code, nil)
	}
	leave := func(actor employee, code int) {
		t.Helper()
		f.expect(f.request("POST", a+"/leave", actor.session, "", ""), code, nil)
	}
	leave(owner, 403)
	remove(owner, owner, 403)
	role(owner, owner, "admin", 403)
	f.accept(a, admin, f.invite(a, owner, admin.email, "admin", 200), 200)
	role(admin, admin, "operator", 403)
	remove(admin, admin, 403)
	f.invite(a, admin, staff.email, "admin", 403)
	protected := f.invite(a, owner, address(), "admin", 200)
	f.expect(f.request("DELETE", a+"/invitations/"+protected, admin.session, "", ""), 403, nil)
	f.expect(f.request("POST", a+"/invitations/"+protected+"/resend", admin.session, "", ""), 403, nil)
	f.accept(a, staff, f.invite(a, admin, staff.email, "operator", 200), 200)
	f.invite(a, staff, address(), "viewer", 403)
	role(admin, staff, "viewer", 200)
	role(admin, staff, "admin", 403)
	role(owner, staff, "owner", 403)
	role(owner, staff, "", 403)
	role(owner, staff, "admin", 200)
	remove(admin, staff, 403)
	role(owner, staff, "operator", 200)
	var members pb.ListMembersResponse
	f.q.Store(0)
	f.expect(f.request("GET", a+"/members", admin.session, "", ""), 200, &members)
	if f.q.Load() != 6 || len(members.Members) != 3 {
		t.Fatal(f.q.Load(), &members)
	}
	pending := f.invite(a, admin, recipient.email, "operator", 200)
	f.now = f.now.Add(time.Minute)
	other := f.invite(b, admin, recipient.email, "viewer", 200)
	role(owner, admin, "operator", 200)
	f.expect(f.request("GET", a+"/members", admin.session, "", ""), 403, nil)
	f.expect(f.request("GET", a, staff.session, "", ""), 200, nil)
	f.expect(f.request("GET", b+"/members", admin.session, "", ""), 200, nil)
	role(owner, admin, "admin", 200)
	f.accept(a, recipient, pending, 404)
	f.accept(b, recipient, other, 200)
	f.now = f.now.Add(time.Minute)
	excluded := f.invite(a, admin, recipient.email, "viewer", 200)
	remove(owner, admin, 200)
	f.accept(a, recipient, excluded, 404)
	f.expect(f.request("GET", a, admin.session, "", ""), 404, nil)
	f.expect(f.request("GET", b, admin.session, "", ""), 200, nil)
	role(owner, staff, "admin", 200)
	f.now = f.now.Add(time.Minute)
	left := f.invite(a, staff, recipient.email, "operator", 200)
	leave(staff, 200)
	f.accept(a, recipient, left, 404)
	f.expect(f.request("GET", a, staff.session, "", ""), 404, nil)
	f.expect(f.request("GET", "profile", staff.session, "", ""), 200, nil)
	var outgoing pb.ListInvitationsResponse
	f.expect(f.request("GET", a+"/invitations", owner.session, "", ""), 200, &outgoing)
	if len(outgoing.Invitations) != 1 || outgoing.Invitations[0].Id != protected {
		t.Fatal(&outgoing)
	}
	for _, event := range []struct {
		action, actor, object string
		success               bool
	}{
		{"change_member_role", owner.id, admin.id, true}, {"change_member_role", admin.id, staff.id, false},
		{"remove_member", owner.id, admin.id, true}, {"leave_organization", staff.id, staff.id, true},
		{"invalidate_invitation", owner.id, pending, true}, {"invalidate_invitation", owner.id, excluded, true},
		{"invalidate_invitation", staff.id, left, true}, {"create_invitation", owner.id, protected, true},
	} {
		var ok bool
		f.check(f.db.QueryRow(t.Context(), `SELECT EXISTS(SELECT FROM organization_events WHERE organization_id=$1 AND action=$2 AND actor_id=$3 AND object_id=$4 AND success=$5)`, strings.TrimPrefix(a, "/organizations/"), event.action, event.actor, event.object, event.success).Scan(&ok))
		if !ok {
			t.Fatal("missing audit", event)
		}
	}
}

func TestPostgresInvitationsDailyLimit(t *testing.T) {
	f := staffSetup(t)
	owner, admin := f.account(), f.account()
	a, b := f.org(owner), f.org(owner)
	f.accept(a, admin, f.invite(a, owner, admin.email, "admin", 200), 200)
	key := f.invite(a, owner, address(), "viewer", 200)
	f.now = f.now.Add(time.Minute)
	f.expect(f.request("POST", a+"/invitations/"+key+"/resend", owner.session, "", ""), 200, nil)
	for n := 3; n < 49; n++ {
		f.invite(a, admin, address(), "operator", 200)
	}
	codes := make(chan int, 2)
	for _, actor := range []employee{admin, owner} {
		go func() {
			codes <- f.request("POST", a+"/invitations", actor.session, fmt.Sprintf(`{"email":%q,"role":"viewer"}`, address()), "").Code
		}()
	}
	got := []int{<-codes, <-codes}
	slices.Sort(got)
	if !slices.Equal(got, []int{200, 429}) {
		t.Fatal(got)
	}
	f.invite(a, owner, address(), "viewer", 429)
	f.invite(b, owner, address(), "viewer", 200)
	f.now = f.now.Add(24*time.Hour - time.Minute)
	f.invite(a, owner, address(), "viewer", 200)
}

func TestPostgresInvitationsIsolation(t *testing.T) {
	f := staffSetup(t)
	ctx := t.Context()
	owner, recipient := f.account(), f.account()
	a, b := f.org(owner), f.org(owner)
	first := f.invite(a, owner, recipient.email, "viewer", 200)
	second := f.invite(b, owner, address(), "operator", 200)
	pool := f.staff.Sessions.Repository.(postgres.Sessions).DB
	conn, err := pool.Acquire(ctx)
	f.check(err)
	defer conn.Release()
	tx, err := conn.Begin(ctx)
	f.check(err)
	defer tx.Rollback(ctx)
	_, err = tx.Exec(ctx, "SELECT set_config('app.organization_id',$1,true),set_config('app.user_id',$2,true)", strings.TrimPrefix(a, "/organizations/"), owner.id)
	f.check(err)
	var visible []string
	f.check(tx.QueryRow(ctx, "SELECT array_agg(id::text) FROM invitations").Scan(&visible))
	if !slices.Equal(visible, []string{first}) {
		t.Fatal("RLS read", visible)
	}
	tag, err := tx.Exec(ctx, "UPDATE invitations SET closed_at=now() WHERE id=$1", second)
	f.check(err)
	if tag.RowsAffected() != 0 {
		t.Fatal("cross-organization update")
	}
	f.check(tx.Commit(ctx))
	var count int
	f.check(conn.QueryRow(ctx, "SELECT count(*) FROM invitations").Scan(&count))
	if count != 0 {
		t.Fatal("tenant scope leaked")
	}
	_, err = f.db.Exec(ctx, "UPDATE users SET email_verified_at=NULL WHERE id=$1", recipient.id)
	f.check(err)
	f.accept(a, recipient, first, 401)
}
