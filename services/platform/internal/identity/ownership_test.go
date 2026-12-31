package identity_test

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	pb "github.com/AntonUpro/voice-ai-platform/proto/gen/go/platform/v1"
	app "github.com/AntonUpro/voice-ai-platform/services/platform/internal/identity/application"
	"github.com/AntonUpro/voice-ai-platform/services/platform/internal/identity/repository/postgres"
	voice "github.com/AntonUpro/voice-ai-platform/services/platform/internal/voice/application"
	calls "github.com/AntonUpro/voice-ai-platform/services/platform/internal/voice/domain"
	voicedb "github.com/AntonUpro/voice-ai-platform/services/platform/internal/voice/repository/postgres"
	"github.com/jackc/pgx/v5/pgconn"
)

func (f *staffFixture) propose(org string, owner, recipient employee, password string, code int) string {
	f.t.Helper()
	w := f.request("POST", org+"/ownership-transfers", owner.session, fmt.Sprintf(`{"recipientId":%q,"password":%q}`, recipient.id, password), "")
	if code != 200 {
		f.expect(w, code, nil)
		return ""
	}
	var out pb.ProposeOwnershipTransferResponse
	f.expect(w, 200, &out)
	if out.Transfer.GetRecipientId() != recipient.id || !out.Transfer.ExpiresAt.AsTime().Equal(f.now.Add(24*time.Hour)) {
		f.t.Fatal(out.Transfer)
	}
	return org + "/ownership-transfers/" + out.Transfer.Id
}

func (f *staffFixture) post(path string, u employee, code int) {
	f.t.Helper()
	f.expect(f.request("POST", path, u.session, "", ""), code, nil)
}

func (f *staffFixture) deletion(org string, u employee, name, password string, code int) {
	f.t.Helper()
	f.expect(f.request("POST", org+"/request-deletion", u.session, fmt.Sprintf(`{"name":%q,"password":%q}`, name, password), ""), code, nil)
}

func (f *staffFixture) role(org string, u employee, want string) {
	f.t.Helper()
	var out pb.GetOrganizationResponse
	f.expect(f.request("GET", org, u.session, "", ""), 200, &out)
	if out.Organization.Role != want || out.Organization.Name != "Test" {
		f.t.Fatal(out.Organization)
	}
}

func TestPostgresOwnershipTransfer(t *testing.T) {
	f := staffSetup(t)
	owner, a, b := f.account(), f.account(), f.account()
	org := f.org(owner)
	for _, u := range []employee{a, b} {
		f.accept(org, u, f.invite(org, owner, u.email, "admin", 200), 200)
	}
	f.propose(org, a, b, f.password, 403)
	f.propose(org, owner, a, "bad", 400)
	f.propose(org, owner, owner, f.password, 403)
	first := f.propose(org, owner, a, f.password, 200)
	f.propose(org, owner, a, f.password, 429)
	var current pb.GetOwnershipTransferResponse
	f.expect(f.request("GET", org+"/ownership-transfers/current", a.session, "", ""), 200, &current)
	if current.Transfer == nil || !strings.HasSuffix(first, current.Transfer.Id) {
		t.Fatal(&current)
	}
	var body string
	f.check(f.db.QueryRow(t.Context(), "SELECT body FROM mail_outbox WHERE recipient=$1 AND subject='Передача владения организацией'", a.email).Scan(&body))
	if !strings.Contains(body, current.Transfer.Id) || strings.Contains(body, f.password) {
		t.Fatal("invalid notification")
	}
	f.role(org, a, "admin")
	f.role(org, owner, "owner")
	f.post(first+"/accept", b, 403)
	f.post(first+"/revoke", a, 403)
	second := f.propose(org, owner, b, f.password, 200)
	f.post(first+"/accept", a, 404)
	f.post(second+"/decline", b, 200)
	f.post(second+"/accept", b, 404)
	offer := func() string { f.now = f.now.Add(time.Minute); return f.propose(org, owner, a, f.password, 200) }
	key := offer()
	f.post(key+"/revoke", owner, 200)
	f.post(key+"/accept", a, 404)
	key = offer()
	for _, role := range []string{"viewer", "admin"} {
		f.expect(f.request("PATCH", org+"/members/"+a.id, owner.session, fmt.Sprintf(`{"role":%q}`, role), ""), 200, nil)
		if role == "viewer" {
			f.propose(org, owner, a, f.password, 403)
		}
	}
	f.post(key+"/accept", a, 404)
	key = offer()
	f.now = f.now.Add(24 * time.Hour)
	a.session = f.login(a.email)
	owner.session = f.login(owner.email)
	f.post(key+"/accept", a, 404)
	key = offer()
	candidate := f.account()
	invite := f.invite(org, owner, candidate.email, "admin", 200)
	a.session = f.login(a.email)
	other := f.login(a.email)
	f.now = f.now.Add(24*time.Hour - time.Microsecond)
	result := make(chan int, 2)
	f.q.Store(0)
	for _, session := range []string{a.session, other} {
		go func() { result <- f.request("POST", key+"/accept", session, "", "").Code }()
	}
	x, y := <-result, <-result
	if !(x == 200 && y == 404 || x == 404 && y == 200) {
		t.Fatal(x, y)
	}
	t.Log("concurrent accept SQL", f.q.Load())
	f.role(org, a, "owner")
	f.role(org, owner, "admin")
	f.accept(org, candidate, invite, 404)
	f.event(org, owner, "propose_transfer", true, 6)
	f.event(org, owner, "revoke_transfer", true, 1)
	f.event(org, b, "decline_transfer", true, 1)
	f.event(org, b, "accept_transfer", false, 1)
	f.event(org, a, "accept_transfer", true, 1)
	f.event(org, owner, "invalidate_transfer", true, 2)
}

func TestPostgresOwnershipDeletion(t *testing.T) {
	f := staffSetup(t)
	ctx := t.Context()
	owner, admin, guest := f.account(), f.account(), f.account()
	org := f.org(owner)
	id := strings.TrimPrefix(org, "/organizations/")
	f.accept(org, admin, f.invite(org, owner, admin.email, "admin", 200), 200)
	invite := f.invite(org, owner, guest.email, "viewer", 200)
	key := f.propose(org, owner, admin, f.password, 200)
	repo := f.staff.Sessions.Repository.(postgres.Sessions)
	v := voice.New(voicedb.New(repo.DB), id, "test")
	caller := voice.Caller{Organization: id, Authorization: []string{"Bearer test"}}
	const issue = `INSERT INTO voice_calls(organization_id,call_id,admission,expires_at,scenario_version)
 VALUES ($1,$2,gen_random_uuid(),now()+interval '1 hour','order-v1') RETURNING admission`
	var admission [16]byte
	f.check(f.db.QueryRow(ctx, issue, id, "before").Scan(&admission))
	f.deletion(org, admin, "Test", f.password, 403)
	f.deletion(org, owner, "Test", "wrong", 400)
	f.deletion(org, owner, "Other", f.password, 400)
	f.q.Store(0)
	f.deletion(org, owner, "Test", f.password, 200)
	t.Log("request deletion SQL", f.q.Load())
	f.expect(f.request("GET", org, admin.session, "", ""), 404, nil)
	for _, u := range []employee{admin, owner} {
		var out pb.ListOrganizationsResponse
		f.expect(f.request("GET", "/organizations", u.session, "", ""), 200, &out)
		if u == admin && len(out.Organizations) != 0 || u == owner && (len(out.Organizations) != 1 || out.Organizations[0].Status != "pending_deletion") {
			t.Fatal(&out)
		}
	}
	f.post(org+"/restore", admin, 403)
	f.accept(org, guest, invite, 404)
	f.post(key+"/accept", admin, 404)
	var pgErr *pgconn.PgError
	if _, err := f.db.Exec(ctx, issue, id, "blocked"); !errors.As(err, &pgErr) || pgErr.Code != "23514" {
		t.Fatal("expected admission check violation", err)
	}
	if _, err := v.Open(ctx, caller, admission[:], "connection"); !errors.Is(err, calls.ErrDenied) {
		t.Fatal(err)
	}
	f.q.Store(0)
	f.post(org+"/restore", owner, 200)
	t.Log("restore SQL", f.q.Load())
	f.role(org, admin, "admin")
	f.role(org, owner, "owner")
	f.accept(org, guest, invite, 404)
	f.post(key+"/accept", admin, 404)
	_, err := v.Open(ctx, caller, admission[:], "connection")
	f.check(err)
	f.deletion(org, owner, "Test", f.password, 200)
	f.now = f.now.Add(app.DeletionPeriod - time.Microsecond)
	owner.session = f.login(owner.email)
	f.post(org+"/restore", owner, 200)
	f.role(org, owner, "owner")
	f.event(org, owner, "request_deletion", true, 2)
	f.event(org, owner, "request_deletion", false, 2)
	f.event(org, admin, "restore_organization", false, 1)
	f.event(org, owner, "restore_organization", true, 2)
	f.event(org, owner, "invalidate_transfer", true, 1)
	f.event(org, owner, "invalidate_invitation", true, 1)
}

func TestPostgresOwnershipCleanup(t *testing.T) {
	f := staffSetup(t)
	ctx := t.Context()
	owner := f.account()
	org := f.org(owner)
	id := strings.TrimPrefix(org, "/organizations/")
	f.deletion(org, owner, "Test", f.password, 200)
	var pgErr *pgconn.PgError
	if _, err := f.db.Exec(ctx, "DELETE FROM memberships WHERE organization_id=$1 AND role='owner'", id); !errors.As(err, &pgErr) || pgErr.ConstraintName != "organization_requires_owner" {
		t.Fatal("expected pending organization to require an owner", err)
	}
	worker := app.Cleanup{Repository: f.staff.Sessions.Repository.(postgres.Sessions), Now: f.staff.Sessions.Now}
	state := func(owners, jobs int) {
		t.Helper()
		var n, j, e int
		f.check(f.db.QueryRow(ctx, `SELECT (SELECT count(*) FROM memberships WHERE organization_id=$1 AND role='owner'),
 (SELECT count(*) FROM organization_cleanup_jobs WHERE organization_id=$1),
 (SELECT count(*) FROM organization_events WHERE organization_id=$1 AND action='queue_cleanup' AND actor_id IS NULL AND success)
 FROM organizations WHERE id=$1 AND name='Test'`, id).Scan(&n, &j, &e))
		if n != owners || j != jobs || e != jobs {
			t.Fatal(n, j, e)
		}
	}
	f.now = f.now.Add(app.DeletionPeriod - time.Microsecond)
	_, err := worker.Process(ctx)
	f.check(err)
	state(1, 0)
	owner.session = f.login(owner.email)
	checkList := func(want int) {
		t.Helper()
		f.q.Store(0)
		var out pb.ListOrganizationsResponse
		f.expect(f.request("GET", "/organizations", owner.session, "", ""), 200, &out)
		t.Log("list organizations SQL", f.q.Load())
		if len(out.Organizations) != want {
			t.Fatalf("got %d available organizations, want %d", len(out.Organizations), want)
		}
	}
	checkList(1)
	f.now = f.now.Add(time.Microsecond)
	checkList(0)
	f.deleteAccount(owner, f.password, 400)
	f.post(org+"/restore", owner, 404)
	state(1, 0)
	// Force failure at the last write, after ownership has been released.
	_, err = f.db.Exec(ctx, fmt.Sprintf("ALTER TABLE organization_events ADD CONSTRAINT reject_cleanup CHECK (organization_id<>'%s' OR action<>'queue_cleanup')", id))
	f.check(err)
	_, failed := worker.Process(ctx)
	_, err = f.db.Exec(ctx, "ALTER TABLE organization_events DROP CONSTRAINT reject_cleanup")
	f.check(err)
	if !errors.As(failed, &pgErr) || pgErr.ConstraintName != "reject_cleanup" {
		t.Fatal("expected rollback", failed)
	}
	state(1, 0)
	f.q.Store(0)
	results := make(chan error, 2)
	for range 2 {
		go func() { _, err := worker.Process(ctx); results <- err }()
	}
	f.check(<-results)
	f.check(<-results)
	t.Log("concurrent cleanup SQL", f.q.Load())
	_, err = worker.Process(ctx)
	f.check(err)
	state(0, 1)
	f.post(org+"/restore", owner, 404)
	f.deleteAccount(owner, f.password, 200)
	state(0, 1)
}

func (f *staffFixture) event(org string, actor employee, action string, success bool, want int) {
	f.t.Helper()
	var count int
	f.check(f.db.QueryRow(f.t.Context(), `SELECT count(*) FROM organization_events
 WHERE organization_id=$1 AND actor_id=$2 AND action=$3 AND success=$4`, strings.TrimPrefix(org, "/organizations/"), actor.id, action, success).Scan(&count))
	if count != want {
		f.t.Fatalf("%s success=%v: got %d events, want %d", action, success, count, want)
	}
}

func TestPostgresOwnershipAcceptDuringDeletion(t *testing.T) {
	f := staffSetup(t)
	owner, admin := f.account(), f.account()
	org := f.org(owner)
	f.accept(org, admin, f.invite(org, owner, admin.email, "admin", 200), 200)
	key := f.propose(org, owner, admin, f.password, 200)
	accepted := make(chan int, 1)
	go func() { accepted <- f.request("POST", key+"/accept", admin.session, "", "").Code }()
	deletion := f.request("POST", org+"/request-deletion", owner.session, fmt.Sprintf(`{"name":"Test","password":%q}`, f.password), "").Code
	accept := <-accepted
	switch {
	case deletion == 200 && accept == 404:
		f.post(org+"/restore", owner, 200)
		f.role(org, owner, "owner")
		f.role(org, admin, "admin")
	case deletion == 403 && accept == 200:
		f.role(org, owner, "admin")
		f.role(org, admin, "owner")
	default:
		t.Fatalf("deletion=%d acceptance=%d", deletion, accept)
	}
}
