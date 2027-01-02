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
sql "$admin" -c "INSERT INTO testing_limits VALUES ('11111111-1111-4111-8111-111111111111','character',100)"
sql "postgresql://voice_app@/postgres?host=$tmp&port=5432" -f services/platform/testdata/agents.sql
echo "PostgreSQL / Scenarios / RLS"
sql "$admin" -c "INSERT INTO organizations(id,name) VALUES ('22222222-2222-4222-8222-222222222222','Other'); INSERT INTO memberships(organization_id,user_id,role) VALUES ('22222222-2222-4222-8222-222222222222','aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa','owner')"
sql "postgresql://voice_app@/postgres?host=$tmp&port=5432" -f services/platform/testdata/scenarios.sql
echo "PostgreSQL / Scenarios / Publication"
PLATFORM_BENCH_DATABASE_URL="postgresql://voice_app@/postgres?host=$tmp&port=5432" \
    go test -count=1 -v -run '^TestPostgres(ScenarioPublication|Simulation)$' ./services/platform
echo 'PostgreSQL / Identity'
IDENTITY_TEST_DATABASE_URL="$admin" go test -count=1 -v -run '^TestPostgres' ./services/platform/internal/identity

PLATFORM_BENCH_DATABASE_URL="postgresql://voice_app@/postgres?host=$tmp&port=5432" \
    go test -run '^$' -bench '^BenchmarkPostgres$/^Organizations$/^(ListLaunchOptions|PrepareLaunch|StartSimulation|SendSimulationEvent|ListScenarioLinks|ChangeScenarioLink|ListAgents|ListAgentsSingle|GetAgent|CreateAgent|UpdateAgent|ArchiveAgent|DeleteAgent|PublishAgent|GetAgentVersion|RestoreAgentVersion|GetScenarioVersion|RestoreScenarioVersion|ListScenarios|ListScenariosSingle|GetScenario|CreateScenario|UpdateScenario|PreviewScenario|DuplicateScenario|SaveScenarioSource|ArchiveScenario|DeleteScenario|PublishScenario)$' -benchmem -benchtime=50x -cpu=2 ./services/platform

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
node services/platform/testdata/catalog.mjs "$tmp/speech" &
speech_pid=$!
pids+=("$speech_pid")
for _ in {1..100}; do [[ -s "$tmp/speech" ]] && break; sleep .05; done
export SPEECH_URL
SPEECH_URL=$(cat "$tmp/speech")
export VOICE_MODEL_URL="$SPEECH_URL"
cabinet="postgresql://postgres@/cabinet?host=$tmp&port=5432"
sql "$cabinet" <<'SQL'
CREATE FUNCTION seed_test_limit() RETURNS trigger LANGUAGE plpgsql SECURITY DEFINER AS $$
BEGIN
    INSERT INTO testing_limits VALUES (NEW.id,'character',24);
    RETURN NEW;
END $$;
CREATE TRIGGER test_limit AFTER INSERT ON organizations FOR EACH ROW EXECUTE FUNCTION seed_test_limit();
SQL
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
export CABINET_PARITY_FILE="$tmp/dialogues.json"
node web/acceptance.mjs
go test -count=1 -v -run '^TestCabinetParity$' ./services/voice-gateway
kill "$speech_pid"
wait "$speech_pid"
[[ $(cat "$tmp/speech.count") == 7 ]]
sql "$cabinet" <<'SQL'
DO $$
BEGIN
    IF (SELECT array_agg(total ORDER BY total) FROM (
        SELECT sum(quantity) total FROM testing_model_usage WHERE reserved_until IS NULL
        AND purpose='voice_preview' AND model='silero-v5-6-ru' AND unit='character'
        GROUP BY organization_id) t) IS DISTINCT FROM ARRAY[11,24]::bigint[]
        OR EXISTS (SELECT FROM testing_model_usage WHERE reserved_until IS NOT NULL)
        OR (SELECT sum(quantity) FROM testing_model_usage WHERE purpose='text_simulation'
            AND model='rusmind-4.7' AND unit='token') IS DISTINCT FROM 74
        OR EXISTS (SELECT FROM voice_calls)
        OR EXISTS (SELECT FROM organization_events e WHERE e::text LIKE '%Оператор%')
    THEN RAISE EXCEPTION 'incorrect preview accounting, call or audit'; END IF;
END $$;
SQL
echo 'Voice preview / testing limits and usage passed'
