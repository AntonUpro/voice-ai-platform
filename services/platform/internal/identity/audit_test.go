package identity_test

import (
	"fmt"
	"net/netip"
	"strings"
	"testing"
	"time"

	pb "github.com/AntonUpro/voice-ai-platform/proto/gen/go/platform/v1"
	app "github.com/AntonUpro/voice-ai-platform/services/platform/internal/identity/application"
	"github.com/AntonUpro/voice-ai-platform/services/platform/internal/identity/repository/postgres"
)

func (f *staffFixture) audit(org string, u employee, query string, code int) *pb.ListAuditEventsResponse {
	f.t.Helper()
	w := f.request("GET", org+"/audit"+query, u.session, "", "")
	if code != 200 {
		f.expect(w, code, nil)
		return nil
	}
	out := new(pb.ListAuditEventsResponse)
	f.expect(w, code, out)
	for _, secret := range []string{f.password, f.hash, u.session, u.email, "token=", "transcript"} {
		if strings.Contains(w.Body.String(), secret) {
			f.t.Fatal("sensitive field in audit")
		}
	}
	return out
}

// Query without a tenant filter to exercise the database policy independently of Platform.
func (f *staffFixture) checkAuditScope(org string, u employee, visible bool) {
	f.t.Helper()
	ctx := f.t.Context()
	tx, err := f.staff.Sessions.Repository.(postgres.Sessions).DB.Begin(ctx)
	f.check(err)
	defer tx.Rollback(ctx)
	id := strings.TrimPrefix(org, "/organizations/")
	_, err = tx.Exec(ctx, "SELECT set_config('app.user_id',$1,true),set_config('app.organization_id',$2,true)", u.id, id)
	f.check(err)
	var own, foreign bool
	f.check(tx.QueryRow(ctx, `SELECT EXISTS(SELECT FROM organization_events WHERE organization_id=$1),
 EXISTS(SELECT FROM organization_events WHERE organization_id<>$1)`, id).Scan(&own, &foreign))
	if own != visible || foreign {
		f.t.Fatal("unexpected audit visibility", own, foreign)
	}
}

func TestPostgresAudit(t *testing.T) {
	f := staffSetup(t)
	owner, admin, user := f.account(), f.account(), f.account()
	org, other := f.org(owner), f.org(owner)
	f.audit(org, employee{}, "", 401)
	f.accept(org, admin, f.invite(org, owner, admin.email, "admin", 200), 200)
	token := f.link(admin.email, "Приглашение в организацию")
	f.audit(other, admin, "", 404)
	f.accept(org, user, f.invite(org, admin, user.email, "operator", 200), 200)
	f.audit(org, user, "", 403)
	f.expect(f.request("PATCH", org+"/members/"+user.id, admin.session, `{"role":"viewer"}`, ""), 200, nil)
	f.audit(org, user, "", 403)
	f.checkAuditScope(org, owner, true)
	f.checkAuditScope(org, user, false)
	f.checkAuditScope(other, admin, false)
	f.post(org+"/leave", user, 200)
	f.now = f.now.Add(time.Minute)
	f.accept(org, user, f.invite(org, admin, user.email, "viewer", 200), 200)
	f.expect(f.request("DELETE", org+"/members/"+user.id, admin.session, "", ""), 200, nil)
	f.post(org+"/leave", owner, 403)
	invitation := f.invite(org, owner, address(), "operator", 200)
	f.now = f.now.Add(time.Minute)
	var resend pb.ResendInvitationResponse
	f.expect(f.request("POST", org+"/invitations/"+invitation+"/resend", owner.session, "", ""), 200, &resend)
	f.expect(f.request("DELETE", org+"/invitations/"+resend.Invitation.Id, owner.session, "", ""), 200, nil)
	key := f.propose(org, owner, admin, f.password, 200)
	f.post(key+"/accept", admin, 200)
	f.deletion(org, admin, "Test", f.password, 200)
	f.audit(org, owner, "", 404)
	f.post(org+"/restore", admin, 200)
	for _, q := range []string{"?pageSize=-1", "?pageSize=101", "?pageToken=bad"} {
		f.audit(org, owner, q, 400)
	}
	f.q.Store(0)
	all := f.audit(org, admin, "", 200)
	if f.q.Load() != 6 {
		t.Fatal(f.q.Load())
	}
	actions := map[string]int{}
	denied := 0
	var index int
	for cursor := ""; ; {
		page := f.audit(org, owner, "?pageSize=3&pageToken="+cursor, 200)
		if len(page.Events) > 3 || strings.Contains(page.String(), token) {
			t.Fatal("invalid page")
		}
		for _, e := range page.Events {
			if index >= len(all.Events) || all.Events[index].Id != e.Id || e.OrganizationId != strings.TrimPrefix(org, "/organizations/") || e.ActorId == "" || e.ObjectType == "" || e.ObjectId == "" || e.OccurredAt == nil {
				t.Fatal(index, e)
			}
			if e.Success {
				actions[e.Action]++
			} else if e.Action == "leave_organization" && e.ActorId == owner.id {
				denied++
			} else {
				t.Fatal(e)
			}
			index++
		}
		if page.NextPageToken == "" {
			break
		}
		if page.NextPageToken == cursor {
			t.Fatal("stuck cursor")
		}
		cursor = page.NextPageToken
	}
	if denied != 1 || index != len(all.Events) {
		t.Fatal(index, len(all.Events))
	}
	for _, action := range strings.Fields(`create_organization grant_owner create_invitation accept_invitation
 resend_invitation replace_invitation revoke_invitation join_organization change_member_role
 leave_organization remove_member propose_transfer accept_transfer request_deletion restore_organization`) {
		if actions[action] == 0 {
			t.Fatal(action, actions)
		}
	}
	var mutable bool
	f.check(f.db.QueryRow(t.Context(), "SELECT has_table_privilege('voice_app','organization_events','UPDATE, DELETE, TRUNCATE')").Scan(&mutable))
	if mutable {
		t.Fatal("mutable audit")
	}
}

func (f *staffFixture) deleteAccount(u employee, password string, code int) {
	f.t.Helper()
	w := f.request("POST", "delete-account", u.session, fmt.Sprintf(`{"password":%q}`, password), "")
	f.expect(w, code, nil)
	if (w.Header().Get("Grpc-Metadata-Clear-Session") == "1") != (code == 200) {
		f.t.Fatal("unexpected session header", w.Header())
	}
}

func TestPostgresDeleteAccount(t *testing.T) {
	f := staffSetup(t)
	ctx := t.Context()
	owner, user := f.account(), f.account()
	other := f.login(user.email)
	active, pending := f.org(owner), f.org(owner)
	f.accept(active, user, f.invite(active, owner, user.email, "admin", 200), 200)
	f.now = f.now.Add(time.Minute)
	f.accept(pending, user, f.invite(pending, owner, user.email, "viewer", 200), 200)
	f.deletion(pending, owner, "Test", f.password, 200)
	f.propose(active, owner, user, f.password, 200)
	f.invite(active, user, address(), "viewer", 200)
	f.deleteAccount(employee{}, f.password, 401)
	f.deleteAccount(user, "", 400)
	f.deleteAccount(user, "wrong", 400)
	f.role(active, user, "admin")
	f.q.Store(0)
	f.deleteAccount(user, f.password, 200)
	t.Log("delete with two memberships SQL", f.q.Load())
	for _, session := range []string{user.session, other} {
		f.expect(f.request("GET", "sessions", session, "", ""), 401, nil)
	}
	var remains bool
	f.check(f.db.QueryRow(ctx, `SELECT EXISTS(SELECT FROM memberships WHERE user_id=$1)
 OR EXISTS(SELECT FROM user_sessions WHERE user_id=$1)
 OR EXISTS(SELECT FROM organization_events WHERE actor_id=$1)
 OR EXISTS(SELECT FROM ownership_transfers WHERE recipient_id=$1 AND closed_at IS NULL)`, user.id).Scan(&remains))
	if remains {
		t.Fatal("account references survived")
	}
	anonymous := map[string]bool{}
	for _, e := range f.audit(active, owner, "", 200).Events {
		if e.ActorId == "" {
			anonymous[e.Action] = true
		}
	}
	for _, action := range strings.Fields("accept_invitation join_organization create_invitation invalidate_transfer invalidate_invitation delete_account") {
		if !anonymous[action] {
			t.Fatal(action, anonymous)
		}
	}
	db := f.staff.Sessions.Repository.(postgres.Sessions).DB
	r := app.Registration{Repository: postgres.Registrations{DB: db}, Queue: f.staff.Queue, Origin: f.staff.Origin, HourlyLimit: 100, Now: f.staff.Sessions.Now}
	f.check(r.Register(ctx, netip.MustParseAddr("192.0.2.10"), "New", user.email, f.password))
	f.check(r.VerifyEmail(ctx, f.link(user.email, "Подтверждение email")))
	fresh := f.login(user.email)
	var newID string
	f.check(f.db.QueryRow(ctx, "SELECT id::text FROM users WHERE email=$1", user.email).Scan(&newID))
	if newID == user.id {
		t.Fatal("account reused")
	}
	f.post(pending+"/restore", owner, 200)
	for _, org := range []string{active, pending} {
		f.expect(f.request("GET", org, fresh, "", ""), 404, nil)
	}
	f.deleteAccount(employee{session: fresh}, f.password, 200)
}

func TestPostgresDeleteAccountOwnership(t *testing.T) {
	f := staffSetup(t)
	owner, admin := f.account(), f.account()
	first, second := f.org(owner), f.org(owner)
	f.accept(second, admin, f.invite(second, owner, admin.email, "admin", 200), 200)
	f.deletion(first, owner, "Test", f.password, 200)
	f.now = f.now.Add(app.DeletionPeriod)
	owner.session = f.login(owner.email)
	admin.session = f.login(admin.email)
	// Keep only the overdue ownership while the worker is delayed.
	key := f.propose(second, owner, admin, f.password, 200)
	f.post(key+"/accept", admin, 200)
	f.deleteAccount(owner, f.password, 400)
	f.role(second, owner, "admin")
	f.now = f.now.Add(time.Minute)
	key = f.propose(second, admin, owner, f.password, 200)
	f.post(key+"/accept", owner, 200)
	worker := app.Cleanup{Repository: f.staff.Sessions.Repository.(postgres.Sessions), Now: f.staff.Sessions.Now}
	for {
		found, err := worker.Process(t.Context())
		f.check(err)
		if !found {
			break
		}
	}
	f.deleteAccount(owner, f.password, 400)
	f.now = f.now.Add(time.Minute)
	key = f.propose(second, owner, admin, f.password, 200)
	f.post(key+"/accept", admin, 200)
	f.deleteAccount(owner, f.password, 200)
	f.role(second, admin, "owner")
}

func TestPostgresDeleteAccountConcurrentTransfer(t *testing.T) {
	f := staffSetup(t)
	owner, admin := f.account(), f.account()
	org := f.org(owner)
	f.accept(org, admin, f.invite(org, owner, admin.email, "admin", 200), 200)
	key := f.propose(org, owner, admin, f.password, 200)
	other := f.login(admin.email)
	accepted := make(chan int, 1)
	go func() { accepted <- f.request("POST", key+"/accept", other, "", "").Code }()
	deleted := f.request("POST", "delete-account", admin.session, fmt.Sprintf(`{"password":%q}`, f.password), "").Code
	accept := <-accepted
	switch {
	case accept == 200 && deleted == 400:
		f.role(org, admin, "owner")
		f.role(org, owner, "admin")
	case accept == 401 && deleted == 200:
		f.role(org, owner, "owner")
	default:
		t.Fatal(accept, deleted)
	}
}
