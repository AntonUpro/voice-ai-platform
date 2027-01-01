BEGIN;

-- graph_id is the key of the same graph in voice_scenario_versions, which is
-- what the voice path reads. It is unique in the organization, so two
-- scenarios never share a graph even when both are at version 1.
CREATE TABLE scenario_versions (
    organization_id uuid NOT NULL,
    scenario_id uuid NOT NULL,
    number integer NOT NULL CHECK (number > 0),
    revision integer NOT NULL CHECK (revision > 0),
    graph_id text NOT NULL,
    configuration jsonb NOT NULL,
    author_id uuid REFERENCES users ON DELETE SET NULL,
    author_name text NOT NULL,
    published_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    comment text NOT NULL DEFAULT '',
    PRIMARY KEY (organization_id, scenario_id, number),
    UNIQUE (organization_id, scenario_id, revision),
    UNIQUE (organization_id, graph_id),
    FOREIGN KEY (organization_id, scenario_id) REFERENCES scenarios,
    FOREIGN KEY (organization_id, graph_id) REFERENCES voice_scenario_versions (organization_id, version)
);

ALTER TABLE scenario_versions ENABLE ROW LEVEL SECURITY;
CREATE POLICY organization_scope ON scenario_versions FOR ALL TO voice_app
    USING (organization_id = nullif(current_setting('app.organization_id', true), '')::uuid);
GRANT SELECT, INSERT ON scenario_versions TO voice_app;

ALTER TABLE scenarios ADD COLUMN published_number integer,
    ADD FOREIGN KEY (organization_id, id, published_number)
        REFERENCES scenario_versions (organization_id, scenario_id, number);

COMMIT;
