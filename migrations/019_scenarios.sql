BEGIN;

CREATE TABLE scenarios (
    organization_id uuid NOT NULL REFERENCES organizations,
    id uuid NOT NULL DEFAULT gen_random_uuid(),
    title text NOT NULL CHECK (title <> ''),
    template_id text NOT NULL,
    PRIMARY KEY (organization_id, id)
);

CREATE TABLE scenario_drafts (
    organization_id uuid NOT NULL,
    scenario_id uuid NOT NULL,
    graph jsonb NOT NULL,
    revision integer NOT NULL DEFAULT 1 CHECK (revision > 0),
    updated_at timestamptz NOT NULL DEFAULT now(),
    updated_by uuid REFERENCES users ON DELETE SET NULL,
    PRIMARY KEY (organization_id, scenario_id),
    FOREIGN KEY (organization_id, scenario_id) REFERENCES scenarios ON DELETE CASCADE
);

ALTER TABLE scenarios ENABLE ROW LEVEL SECURITY;
ALTER TABLE scenario_drafts ENABLE ROW LEVEL SECURITY;
CREATE POLICY organization_scope ON scenarios FOR ALL TO voice_app
    USING (organization_id = nullif(current_setting('app.organization_id', true), '')::uuid);
CREATE POLICY organization_scope ON scenario_drafts FOR ALL TO voice_app
    USING (organization_id = nullif(current_setting('app.organization_id', true), '')::uuid);
GRANT SELECT, INSERT, UPDATE ON scenarios, scenario_drafts TO voice_app;

COMMIT;
