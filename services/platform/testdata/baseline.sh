#!/usr/bin/env bash
# Run from the repository root with PostgreSQL binaries on PATH.
set -euo pipefail
tmp=$(mktemp -d /tmp/platform-bench.XXXXXXXX)
cleanup() {
    if [[ -f "$tmp/db/postmaster.pid" ]]; then
        pg_ctl -D "$tmp/db" -m fast -w stop
    fi
    rm -rf -- "$tmp"
}
trap cleanup EXIT
initdb -D "$tmp/db" -U postgres -A trust --no-locale -E UTF8 > /dev/null
pg_ctl -D "$tmp/db" -l "$tmp/log" -o "-k $tmp -h ''" -w start || { cat "$tmp/log"; exit 1; }
admin="postgresql://postgres@/postgres?host=$tmp"
app="postgresql://voice_app@/postgres?host=$tmp"
postgres --version
go version
VOICE_TEST_DATABASE_URL="$admin" go test -race -count=1 -run '^TestPostgresVoice$' ./services/platform/internal/voice
psql -Xq "$admin" -v ON_ERROR_STOP=1 -f migrations/006_mail.sql
psql -Xq "$admin" -v ON_ERROR_STOP=1 -f migrations/007_registration.sql
psql -Xq "$admin" -v ON_ERROR_STOP=1 -f migrations/008_sessions.sql
psql -Xq "$admin" -v ON_ERROR_STOP=1 -f migrations/009_passwords.sql
psql -Xq "$admin" -v ON_ERROR_STOP=1 -f migrations/010_organizations.sql
psql -Xq "$admin" -v ON_ERROR_STOP=1 -f migrations/011_invitations.sql
psql -Xq "$admin" -v ON_ERROR_STOP=1 -f migrations/012_ownership.sql
psql -Xq "$admin" -v ON_ERROR_STOP=1 -f migrations/013_audit.sql
psql -Xq "$admin" -v ON_ERROR_STOP=1 -f migrations/014_restorable_organizations.sql
psql -Xq "$admin" -v ON_ERROR_STOP=1 -f migrations/015_agents.sql
psql -Xq "$admin" -v ON_ERROR_STOP=1 -f migrations/016_agent_speech.sql
psql -Xq "$admin" -v ON_ERROR_STOP=1 -f migrations/017_agent_behavior.sql
psql -Xq "$admin" -v ON_ERROR_STOP=1 -f migrations/018_voice_preview.sql
psql -Xq "$admin" -v ON_ERROR_STOP=1 -f migrations/019_scenarios.sql
psql -Xq "$admin" -v ON_ERROR_STOP=1 -f migrations/020_scenario_variables.sql
psql -Xq "$admin" -v ON_ERROR_STOP=1 -f migrations/022_scenario_source.sql
psql -Xq "$admin" -v ON_ERROR_STOP=1 -f migrations/023_agent_versions.sql
psql -Xq "$admin" -v ON_ERROR_STOP=1 -f migrations/024_scenario_versions.sql
psql -Xq "$admin" -v ON_ERROR_STOP=1 -f migrations/025_archive.sql
psql -Xq "$admin" -v ON_ERROR_STOP=1 -f migrations/026_scenario_links.sql
MAIL_TEST_MAILPIT=0 MAIL_TEST_DATABASE_URL="$app" go test -race -count=1 -run '^TestPostgresMail$' ./services/platform/internal/mail

IDENTITY_TEST_DATABASE_URL="$admin" go test -race -count=1 -run '^TestPostgres(Registration|Sessions|Passwords|Organizations|Invitations.*|Ownership.*|Audit.*|DeleteAccount.*)$' ./services/platform/internal/identity

for run in 1 2 3; do
    name="baseline$run"
    psql -Xq "$admin" -v ON_ERROR_STOP=1 -c "CREATE DATABASE $name"
    for file in migrations/*.sql services/platform/testdata/identity.sql; do
        psql -Xq "postgresql://postgres@/$name?host=$tmp" -v ON_ERROR_STOP=1 -f "$file"
    done
    PLATFORM_BENCH_DATABASE_URL="postgresql://voice_app@/$name?host=$tmp" \
        go test -run '^$' -bench '^BenchmarkPostgres$/(Self|Append|Enqueue|RequestPasswordReset|Organizations)$' -benchtime=2000x -cpu=4 -benchmem ./services/platform
done
PLATFORM_BENCH_DATABASE_URL="postgresql://voice_app@/$name?host=$tmp" \
    go test -run '^$' -bench '^BenchmarkPostgres$/^Register$' -benchtime=20x -cpu=4 -benchmem ./services/platform
go test -run '^$' -bench '^BenchmarkAppendMemory$' -count=3 -cpu=4 -benchmem ./services/platform/internal/voice
