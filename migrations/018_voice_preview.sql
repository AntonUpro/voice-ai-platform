BEGIN;

CREATE TABLE testing_limits (
    organization_id uuid NOT NULL REFERENCES organizations,
    unit text NOT NULL,
    max_units bigint NOT NULL CHECK (max_units >= 0),
    PRIMARY KEY (organization_id, unit)
);

CREATE TABLE testing_model_usage (
    organization_id uuid NOT NULL REFERENCES organizations,
    id uuid NOT NULL DEFAULT gen_random_uuid(),
    purpose text NOT NULL,
    model text NOT NULL,
    unit text NOT NULL,
    quantity integer NOT NULL CHECK (quantity > 0),
    created_at timestamptz NOT NULL DEFAULT now(),
    -- NULL after successful synthesis. Expired reservations do not consume quota.
    reserved_until timestamptz,
    PRIMARY KEY (organization_id, id)
);

ALTER TABLE testing_limits ENABLE ROW LEVEL SECURITY;
ALTER TABLE testing_model_usage ENABLE ROW LEVEL SECURITY;
CREATE POLICY organization_scope ON testing_limits FOR ALL TO voice_app
    USING (organization_id = nullif(current_setting('app.organization_id', true), '')::uuid);
CREATE POLICY organization_scope ON testing_model_usage FOR ALL TO voice_app
    USING (organization_id = nullif(current_setting('app.organization_id', true), '')::uuid);
GRANT SELECT ON testing_limits TO voice_app;
GRANT SELECT, INSERT, UPDATE (reserved_until), DELETE ON testing_model_usage TO voice_app;

COMMIT;
