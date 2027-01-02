BEGIN;

CREATE TABLE scenario_links (
    organization_id uuid NOT NULL,
    agent_id uuid NOT NULL,
    scenario_id uuid NOT NULL,
    is_default boolean NOT NULL DEFAULT false,
    PRIMARY KEY (organization_id, agent_id, scenario_id),
    FOREIGN KEY (organization_id, agent_id) REFERENCES agents ON DELETE CASCADE,
    FOREIGN KEY (organization_id, scenario_id) REFERENCES scenarios ON DELETE CASCADE
);
CREATE UNIQUE INDEX scenario_links_default ON scenario_links (organization_id, agent_id) WHERE is_default;
CREATE INDEX scenario_links_by_scenario ON scenario_links (organization_id, scenario_id);
ALTER TABLE scenario_links ENABLE ROW LEVEL SECURITY;
CREATE POLICY organization_scope ON scenario_links FOR ALL TO voice_app
    USING (organization_id = nullif(current_setting('app.organization_id', true), '')::uuid);
GRANT SELECT, INSERT, DELETE, UPDATE (is_default) ON scenario_links TO voice_app;

-- Keep both identifiers even after the draft is deleted.
ALTER TABLE organization_events ADD COLUMN linked_scenario_id uuid;

COMMIT;
