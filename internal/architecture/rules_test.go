package architecture

import "testing"

func TestImportRules(t *testing.T) {
	const pg = "github.com/jackc/pgx/v5/pgxpool"
	const rpc = "google.golang.org/grpc/status"
	const proto = "proto/gen/go/platform/v1"
	const feature = platform + "example/"
	for _, tc := range []struct {
		from, to string
		allowed  bool
	}{
		{feature + "domain", feature + "application", false},
		{feature + "domain/values", pg, false},
		{feature + "domain", rpc, false},
		{feature + "application", proto, false},
		{feature + "application", platform + "mail/smtp", false},
		{feature + "application", feature + "repository/postgres", false},
		{feature + "application", platform + "dbscope", false},
		{feature + "transport/grpc", pg, false},
		{feature + "transport/http", feature + "repository/memory", false},
		{feature + "repository/postgres", rpc, false},
		{feature + "repository/postgres", feature + "transport/http", false},
		{"services/api-gateway", "database/sql", false},
		{gateway + "platform", pg, false},
		{gateway + "session", gateway + "speech", false},
		{"internal/dialogue", proto, false},
		{feature + "domain", "internal/dialogue", true},
		{feature + "application", feature + "domain", true},
		{feature + "repository/postgres", feature + "application", true},
		{feature + "repository/postgres", pg, true},
		{feature + "transport/grpc", feature + "application", true},
		{feature + "transport/grpc", proto, true},
		{gateway + "session", "internal/dialogue", true},
		{gateway + "platform", rpc, true},
		{"services/platform", pg, true},
	} {
		if reason := violation(tc.from, tc.to); (reason == "") != tc.allowed {
			t.Errorf("%s -> %s: want allowed=%t, reason=%q", tc.from, tc.to, tc.allowed, reason)
		}
	}
}
