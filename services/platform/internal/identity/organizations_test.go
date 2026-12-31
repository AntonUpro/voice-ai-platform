package identity_test

import (
	"crypto/rand"
	"fmt"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/AntonUpro/voice-ai-platform/internal/organization"
	pb "github.com/AntonUpro/voice-ai-platform/proto/gen/go/platform/v1"
	"github.com/AntonUpro/voice-ai-platform/services/platform/internal/identity/domain"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
)

func TestPostgresOrganizations(t *testing.T) {
	ctx := t.Context()
	now := time.Now().UTC().Truncate(time.Microsecond)
	db, q, request, server := identityHTTP(t, ctx, func() time.Time { return now })
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	exec := func(sql string, args ...any) { t.Helper(); _, err := db.Exec(ctx, sql, args...); check(err) }
	expect := func(w *httptest.ResponseRecorder, code int, msg proto.Message) {
		t.Helper()
		if w.Code != code {
			t.Fatalf("want %d, got %d: %s", code, w.Code, w.Body)
		}
		if msg != nil {
			check(protojson.Unmarshal(w.Body.Bytes(), msg))
		}
	}
	password := rand.Text()
	hash := domain.HashPassword(password)
	login := func() (string, string) {
		email := rand.Text() + "@example.invalid"
		var id string
		check(db.QueryRow(ctx, "INSERT INTO users(name,email,password_hash,email_verified_at) VALUES ('Test',$1,$2,now()) RETURNING id::text", email, hash).Scan(&id))
		w := request("POST", "login", "", fmt.Sprintf(`{"email":%q,"password":%q}`, email, password), "")
		expect(w, 200, nil)
		return id, w.Header().Get("Grpc-Metadata-Session-Token")
	}
	ownerID, owner := login()
	userID, user := login()
	const path = "/organizations"
	list := func(token string) []*pb.Organization {
		var out pb.ListOrganizationsResponse
		q.Store(0)
		expect(request("GET", path, token, "", ""), 200, &out)
		if q.Load() != 4 {
			t.Fatalf("list SQL=%d", q.Load())
		}
		return out.Organizations
	}
	if len(list(owner)) != 0 {
		t.Fatal("unexpected initial membership")
	}
	expect(request("POST", path, "", `{"name":"X"}`, ""), 401, nil)
	expect(request("POST", path, owner, `{"name":" "}`, ""), 400, nil)
	create := func() string {
		var out pb.CreateOrganizationResponse
		expect(request("POST", path, owner, `{"name":"Shop"}`, ""), 200, &out)
		o := out.Organization
		if !organization.ValidID(o.Id) || o.Role != "owner" || o.Timezone != "Europe/Moscow" || o.Status != "active" {
			t.Fatal(o)
		}
		return o.Id
	}
	a, b, c := create(), create(), create()
	if len(list(owner)) != 3 || len(list(user)) != 0 {
		t.Fatal("incorrect ownership")
	}
	exec("INSERT INTO memberships(organization_id,user_id,role) VALUES ($1,$3,'admin'),($2,$3,'viewer')", a, b, userID)
	// Sharing an organization does not give its owner control of another user's sessions.
	var sessions pb.ListSessionsResponse
	expect(request("GET", "sessions", user, "", ""), 200, &sessions)
	if len(sessions.Sessions) != 1 {
		t.Fatal("expected one session")
	}
	expect(request("DELETE", "sessions/"+sessions.Sessions[0].Id, owner, "", ""), 404, nil)
	orgs := list(user)
	if len(orgs) != 2 {
		t.Fatal(orgs)
	}
	for _, o := range orgs {
		if map[string]string{a: "admin", b: "viewer"}[o.Id] != o.Role {
			t.Fatal(o)
		}
	}
	get := func(id string) *pb.Organization {
		var out pb.GetOrganizationResponse
		expect(request("GET", path+"/"+id, user, "", ""), 200, &out)
		return out.Organization
	}
	patch := func(id, token, body string) *httptest.ResponseRecorder {
		return request("PATCH", path+"/"+id, token, body, "")
	}
	const change = `{"name":"New","timezone":"Asia/Yekaterinburg"}`
	for _, id := range []string{c, "00000000-0000-0000-0000-000000000000", "invalid"} {
		expect(request("GET", path+"/"+id, user, "", ""), 404, nil)
		expect(patch(id, user, change), 404, nil)
	}
	expect(patch(a, user, `{"timezone":"Mars/Test"}`), 400, nil)
	expect(patch(a, user, `{"name":""}`), 400, nil)
	expect(patch(a, owner, change), 200, nil)
	first, second := make(chan *httptest.ResponseRecorder, 1), make(chan *httptest.ResponseRecorder, 1)
	go func() { first <- patch(a, user, `{"name":"Admin","timezone":"UTC"}`) }()
	go func() { second <- patch(b, user, change) }()
	expect(<-first, 200, nil)
	expect(<-second, 403, nil)
	if x, y := get(a), get(b); x.Name != "Admin" || x.Timezone != "UTC" || y.Name != "Shop" || y.Timezone != "Europe/Moscow" {
		t.Fatal(x, y)
	}
	// A concurrent partial edit by a second account must preserve the other field.
	go func() { first <- patch(a, user, `{"name":"Together"}`) }()
	go func() { second <- patch(a, owner, `{"timezone":"Asia/Omsk"}`) }()
	expect(<-first, 200, nil)
	expect(<-second, 200, nil)
	if x := get(a); x.Name != "Together" || x.Timezone != "Asia/Omsk" {
		t.Fatal(x)
	}
	direct := metadata.NewIncomingContext(ctx, metadata.Pairs("session-token", user, "user-id", ownerID, "role", "owner"))
	update := &pb.UpdateOrganizationRequest{OrganizationId: b, Name: proto.String("Denied")}
	if _, err := server.UpdateOrganization(ctx, update); status.Code(err) != codes.Unauthenticated {
		t.Fatal(err)
	}
	if _, err := server.UpdateOrganization(direct, update); status.Code(err) != codes.PermissionDenied {
		t.Fatal(err)
	}
	if _, err := server.GetOrganization(direct, &pb.GetOrganizationRequest{OrganizationId: c}); status.Code(err) != codes.NotFound {
		t.Fatal(err)
	}
	exec("UPDATE memberships SET role='operator' WHERE organization_id=$1 AND user_id=$2", a, userID)
	expect(patch(a, user, change), 403, nil)
	update.OrganizationId = a
	if _, err := server.UpdateOrganization(direct, update); status.Code(err) != codes.PermissionDenied {
		t.Fatal("demoted member", err)
	}
	exec("DELETE FROM memberships WHERE organization_id=$1 AND user_id=$2", a, userID)
	expect(patch(a, user, change), 404, nil)
	if _, err := server.UpdateOrganization(direct, update); status.Code(err) != codes.NotFound {
		t.Fatal("removed member", err)
	}
	if got := list(user); len(got) != 1 || got[0].Id != b {
		t.Fatal(got)
	}
	var created, granted, changed, denied int
	check(db.QueryRow(ctx, `SELECT
 count(*) FILTER(WHERE action='create_organization' AND actor_id=$1 AND object_type='organization' AND object_id=organization_id AND success),
 count(*) FILTER(WHERE action='grant_owner' AND actor_id=$1 AND object_type='membership' AND object_id=$1 AND success),
 count(*) FILTER(WHERE action='update_organization' AND actor_id=$2 AND object_type='organization' AND object_id=$3 AND organization_id=$3 AND success),
 count(*) FILTER(WHERE action='update_organization' AND actor_id=$2 AND object_id=organization_id AND NOT success)
 FROM organization_events WHERE occurred_at=$4 AND organization_id IN ($3,$5,$6)`, ownerID, userID, a, now, b, c).Scan(&created, &granted, &changed, &denied))
	if created != 3 || granted != 3 || changed != 2 || denied != 4 {
		t.Fatalf("events %d %d %d %d", created, granted, changed, denied)
	}
	var mutable bool
	check(db.QueryRow(ctx, `SELECT has_table_privilege('voice_app','organization_events','UPDATE, DELETE, TRUNCATE')`).Scan(&mutable))
	if mutable {
		t.Fatal("voice_app can modify existing audit events")
	}
	// Simulate unavailable audit storage in this disposable database.
	exec("REVOKE INSERT ON organization_events FROM voice_app")
	defer exec("GRANT INSERT ON organization_events TO voice_app")
	expect(request("POST", path, owner, `{"name":"Rollback"}`, ""), 500, nil)
	expect(patch(b, owner, change), 500, nil)
	if len(list(owner)) != 3 || get(b).Name != "Shop" {
		t.Fatal("unaudited change committed")
	}
	remaining := &pb.GetOrganizationRequest{OrganizationId: b}
	if _, err := server.GetOrganization(direct, remaining); err != nil {
		t.Fatal(err)
	}
	expect(request("DELETE", "sessions/"+sessions.Sessions[0].Id, user, "", ""), 200, nil)
	expect(request("GET", path+"/"+b, user, "", ""), 401, nil)
	if _, err := server.GetOrganization(direct, remaining); status.Code(err) != codes.Unauthenticated {
		t.Fatal("revoked session", err)
	}
}
