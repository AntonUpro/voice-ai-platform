#!/usr/bin/env bash
set -euo pipefail
PATH="$(pg_config --bindir):$PATH"
tmp=$(mktemp -d /tmp/identity.XXXXXXXX)
pids=()
mailpit=
cleanup() {
    local code=$?
    for pid in "${pids[@]}"; do kill "$pid" 2>/dev/null || true; done
    wait || true
    if [[ -f "$tmp/db/postmaster.pid" ]]; then pg_ctl -D "$tmp/db" -m fast -w stop; fi
    if [[ -n "$mailpit" ]]; then docker rm -f "$mailpit" >/dev/null; fi
    if ((code)); then tail -n 15 "$tmp"/*.log; fi
    rm -rf -- "$tmp"
}
trap cleanup EXIT
initdb -D "$tmp/db" -U postgres -A trust --no-locale -E UTF8 >/dev/null
pg_ctl -D "$tmp/db" -l "$tmp/postgres.log" -o "-k $tmp -h '' -p 5432" -w start
admin="postgresql://postgres@/postgres?host=$tmp&port=5432"
sql() { psql -Xq "$1" -v ON_ERROR_STOP=1 "${@:2}"; }
migrate() {
    for file in migrations/*.sql; do sql "$1" -f "$file"; done
}
echo 'PostgreSQL / Voice / RLS'
sql "$admin" -c 'CREATE DATABASE history'
VOICE_TEST_DATABASE_URL="postgresql://postgres@/history?host=$tmp&port=5432" go test -count=1 -v -run '^TestPostgresVoice$' ./services/platform/internal/voice
migrate "$admin"
echo "PostgreSQL / Agents / RLS"
sql "$admin" -f services/platform/testdata/identity.sql
sql "postgresql://voice_app@/postgres?host=$tmp&port=5432" -f services/platform/testdata/agents.sql
echo 'PostgreSQL / Identity'
IDENTITY_TEST_DATABASE_URL="$admin" go test -count=1 -v -run '^TestPostgres' ./services/platform/internal/identity

echo 'Mailpit'
mailpit=$(docker run -d --rm -p 127.0.0.1::1025 -p 127.0.0.1::8025 axllent/mailpit:latest)
MAILPIT_SMTP_PORT=$(docker port "$mailpit" 1025/tcp | cut -d: -f2)
MAILPIT_HTTP_PORT=$(docker port "$mailpit" 8025/tcp | cut -d: -f2)
export MAILPIT_SMTP_PORT MAILPIT_HTTP_PORT
ready() { curl -fs --retry 15 --retry-all-errors --retry-delay 1 --max-time 3 "$1" >/dev/null || { echo "Not ready: $1" >&2; return 1; }; }
ready "http://127.0.0.1:$MAILPIT_HTTP_PORT/api/v1/messages"
sql "$admin" -c 'CREATE DATABASE cabinet'
migrate "postgresql://postgres@/cabinet?host=$tmp&port=5432"
export DATABASE_URL="postgresql://voice_app@/cabinet?host=$tmp&port=5432"
MAIL_TEST_MAILPIT=1 MAIL_TEST_DATABASE_URL="$DATABASE_URL" go test -count=1 -v -run '^TestPostgresMail$' ./services/platform/internal/mail

echo 'Chromium / HTTP'
go build -o "$tmp/platform" ./services/platform
go build -o "$tmp/gateway" ./services/api-gateway
export MODEL_CATALOG_FILE="$tmp/models.json" VOICE_SAMPLE_DIR="$tmp/samples"
node services/platform/testdata/catalog.mjs
export WEB_ORIGIN=http://localhost:5195
export PLATFORM_GRPC_PORT=19015 GATEWAY_PORT=18015
export SYSTEM_SERVICE_ADDR=127.0.0.1:$PLATFORM_GRPC_PORT
export VITE_API_PROXY_TARGET=http://127.0.0.1:$GATEWAY_PORT
SMTP_ADDR="127.0.0.1:$MAILPIT_SMTP_PORT" SMTP_STARTTLS=false SMTP_USERNAME='' SMTP_PASSWORD='' \
    "$tmp/platform" >"$tmp/platform.log" 2>&1 &
pids+=("$!")
"$tmp/gateway" >"$tmp/gateway.log" 2>&1 &
pids+=("$!")
(cd web && exec node_modules/.bin/vite --port 5195) >"$tmp/vite.log" 2>&1 &
pids+=("$!")
ready "$WEB_ORIGIN/health/ready"
for pid in "${pids[@]}"; do kill -0 "$pid"; done
node web/acceptance.mjs
