BEGIN;

-- Temporary text tests. Calls, transcripts and analytics never read this table.
CREATE TABLE simulations (
    organization_id uuid NOT NULL REFERENCES organizations,
    id uuid NOT NULL DEFAULT gen_random_uuid(),
    user_id uuid NOT NULL REFERENCES users ON DELETE CASCADE,
    snapshot jsonb NOT NULL,
    position jsonb NOT NULL,
    updated_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (organization_id, id)
);
CREATE INDEX simulations_by_user ON simulations (organization_id, user_id);
ALTER TABLE simulations ENABLE ROW LEVEL SECURITY;
CREATE POLICY organization_scope ON simulations FOR ALL TO voice_app
    USING (organization_id = nullif(current_setting('app.organization_id', true), '')::uuid);
GRANT SELECT, INSERT, DELETE, UPDATE (position, updated_at) ON simulations TO voice_app;

COMMIT;
