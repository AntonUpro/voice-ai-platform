BEGIN;

CREATE TABLE voice_scenario_versions (
    organization_id text NOT NULL,
    version text NOT NULL CHECK (btrim(version) <> '' AND version <> 'order-v1'),
    graph text NOT NULL CHECK (graph IS JSON OBJECT WITH UNIQUE KEYS),
    PRIMARY KEY (organization_id, version)
);

-- order-v1 is embedded in the gateway and has no external version row.
ALTER TABLE voice_calls
    ADD COLUMN graph_version text GENERATED ALWAYS AS (nullif(scenario_version, 'order-v1')) STORED,
    ADD COLUMN scenario_variables jsonb NOT NULL DEFAULT '{}' CHECK (
        jsonb_typeof(scenario_variables) = 'object'
        AND NOT jsonb_path_exists(scenario_variables, '$.* ? (@.type() != "string")')
    ),
    ADD FOREIGN KEY (organization_id, graph_version)
        REFERENCES voice_scenario_versions (organization_id, version),
    ADD CHECK (pinned_version IS NULL OR pinned_version = scenario_version);

CREATE FUNCTION reject_voice_configuration_change() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
    RAISE EXCEPTION 'voice configuration is immutable' USING ERRCODE = '23514';
END;
$$;

CREATE TRIGGER immutable_voice_version BEFORE UPDATE OR DELETE ON voice_scenario_versions
    FOR EACH ROW EXECUTE FUNCTION reject_voice_configuration_change();

CREATE TRIGGER immutable_call_configuration BEFORE UPDATE ON voice_calls
    FOR EACH ROW WHEN (
        OLD.organization_id IS DISTINCT FROM NEW.organization_id OR
        OLD.scenario_version IS DISTINCT FROM NEW.scenario_version OR
        OLD.scenario_variables IS DISTINCT FROM NEW.scenario_variables
    ) EXECUTE FUNCTION reject_voice_configuration_change();

COMMIT;
