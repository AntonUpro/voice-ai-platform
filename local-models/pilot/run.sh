#!/bin/sh
set -eu
cd "$(dirname "$0")"
case "${1:-}" in 1|5|100) count=$1 ;; *) echo 'Usage: run.sh 1|5|100' >&2; exit 2 ;; esac
batch=$(python3 -c 'import uuid; print(uuid.uuid4())')
sql() {
    ./compose.sh exec -T db psql -U voice_app -d postgres -Atq -v ON_ERROR_STOP=1 \
        -1 -c "SET LOCAL app.organization_id = '11111111-1111-4111-8111-111111111111'" -c "$1"
}
ids=$(sql "INSERT INTO voice_calls (organization_id,call_id,scenario_version,admission,expires_at)
SELECT '11111111-1111-4111-8111-111111111111','$batch-'||n,'order-v1',gen_random_uuid(),now()+interval '20 minutes'
FROM generate_series(1,$count) n RETURNING admission")
echo "batch $batch"
status=0
printf '%s\n' "$ids" | ./compose.sh exec -T caller python /pilot/caller.py || status=$?
# AudioSocket sends the hangup before Finish. Wait for the bounded delivery.
attempt=0
while [ "$(sql "SELECT count(*) FROM voice_calls WHERE call_id LIKE '$batch-%' AND finished_at IS NULL")" != 0 ]; do
    attempt=$((attempt+1))
    if [ "$attempt" -ge 6 ]; then status=1; break; fi
    sleep 1
done
sql "SELECT reason,intent,model_failed,dialogue_outcome,terminal_node,count(*),sum(turns) FROM voice_calls c
CROSS JOIN LATERAL (SELECT count(*) turns FROM voice_turns t WHERE t.session_id=c.session_id) h
WHERE call_id LIKE '$batch-%' GROUP BY 1,2,3,4,5"
./compose.sh exec -T gateway wget -qO- http://127.0.0.1:9093/metrics

ok=$(sql "SELECT count(*) FROM voice_calls c
WHERE call_id LIKE '$batch-%' AND reason='completed' AND intent='yes' AND NOT model_failed
AND pinned_version='order-v1' AND dialogue_outcome='finish' AND terminal_node='accepted'
AND (SELECT string_agg(speaker,',' ORDER BY sequence) FROM voice_turns t
WHERE t.session_id=c.session_id)='agent,caller,agent'")
echo "Verified histories: $ok/$count"
[ "$ok" = "$count" ] || exit 1
exit "$status"
