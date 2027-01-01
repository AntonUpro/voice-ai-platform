BEGIN;

CREATE TABLE agent_versions (
    organization_id uuid NOT NULL,
    agent_id uuid NOT NULL,
    number integer NOT NULL CHECK (number > 0),
    revision integer NOT NULL CHECK (revision > 0),
    configuration jsonb NOT NULL,
    author_id uuid REFERENCES users ON DELETE SET NULL,
    author_name text NOT NULL,
    published_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    comment text NOT NULL DEFAULT '',
    PRIMARY KEY (organization_id, agent_id, number),
    UNIQUE (organization_id, agent_id, revision),
    FOREIGN KEY (organization_id, agent_id) REFERENCES agents
);

ALTER TABLE agent_versions ENABLE ROW LEVEL SECURITY;
CREATE POLICY organization_scope ON agent_versions FOR ALL TO voice_app
    USING (organization_id = nullif(current_setting('app.organization_id', true), '')::uuid);
GRANT SELECT, INSERT ON agent_versions TO voice_app;

ALTER TABLE agents ADD COLUMN published_number integer,
    ADD FOREIGN KEY (organization_id, id, published_number)
        REFERENCES agent_versions (organization_id, agent_id, number);
ALTER TABLE organization_events ADD COLUMN object_version integer CHECK (object_version > 0);

COMMIT;
