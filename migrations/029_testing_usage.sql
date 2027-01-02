BEGIN;

GRANT INSERT, UPDATE (max_units), DELETE ON testing_limits TO voice_app;

CREATE FUNCTION testing_limit(org uuid, resource text) RETURNS bigint
LANGUAGE sql STABLE AS $$
    SELECT coalesce(
        (SELECT max_units FROM testing_limits WHERE organization_id = org AND unit = resource),
        CASE resource WHEN 'agent' THEN 20 WHEN 'scenario' THEN 100 WHEN 'simulation' THEN 5 END
    )
$$;

ALTER TABLE testing_model_usage
    ADD COLUMN cost_rub numeric CHECK (cost_rub >= 0),
    ADD COLUMN request_id text;
CREATE UNIQUE INDEX testing_request ON testing_model_usage (organization_id, purpose, request_id)
    WHERE request_id IS NOT NULL;
CREATE INDEX testing_usage_unit ON testing_model_usage (organization_id, unit);
GRANT UPDATE (quantity) ON testing_model_usage TO voice_app;

COMMIT;
