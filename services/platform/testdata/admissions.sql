-- Synthetic calls for a disposable database. Each execution issues new admissions.
BEGIN;

INSERT INTO voice_scenario_versions (organization_id, version, graph)
VALUES ('11111111-1111-4111-8111-111111111111', 'delivery-v1', $graph$
{
  "start_node": "ask",
  "nodes": {
    "ask": {
      "type": "question",
      "text": "{{name}}, вам удобно получить заказ {{order_id}} завтра?",
      "transitions": {"yes": "agreed", "no": "reschedule", "unknown": "unresolved"}
    },
    "agreed": {"type": "finish", "text": "Спасибо за ответ!"},
    "reschedule": {"type": "finish", "text": "Понял, завтра неудобно."},
    "unresolved": {"type": "finish", "text": "Не удалось уточнить ответ."}
  }
}
$graph$)
ON CONFLICT DO NOTHING;

INSERT INTO voice_calls (organization_id, call_id, admission, expires_at, scenario_version, scenario_variables)
VALUES
    ('11111111-1111-4111-8111-111111111111', gen_random_uuid()::text, gen_random_uuid(), now() + interval '10 minutes',
     'order-v1', '{}'),
    ('11111111-1111-4111-8111-111111111111', gen_random_uuid()::text, gen_random_uuid(), now() + interval '10 minutes',
     'delivery-v1', '{"name":"Ира","order_id":"1452"}')
RETURNING call_id, admission, scenario_version;

COMMIT;
