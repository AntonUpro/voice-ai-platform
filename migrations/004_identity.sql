BEGIN;

LOCK TABLE voice_calls, voice_turns, voice_scenario_versions IN ACCESS EXCLUSIVE MODE;

-- On upgrade the operator supplies this temporary table in the same connection.
CREATE TEMP TABLE IF NOT EXISTS identity_owners (
    legacy_id text, organization_id uuid, owner_email text, owner_name text
);
ALTER TABLE pg_temp.identity_owners
    ADD PRIMARY KEY (legacy_id),
    ADD UNIQUE (organization_id),
    ALTER organization_id SET NOT NULL,
    ALTER owner_email SET NOT NULL,
    ALTER owner_name SET NOT NULL;

DO $$
BEGIN
    IF EXISTS (
        SELECT 1 FROM (
            SELECT organization_id AS legacy_id FROM voice_calls
            UNION SELECT organization_id FROM voice_scenario_versions
        ) source
        FULL JOIN pg_temp.identity_owners mapping USING (legacy_id)
        WHERE source.legacy_id IS NULL OR mapping.legacy_id IS NULL
    ) THEN
        RAISE EXCEPTION 'identity_owners must match all legacy organizations exactly';
    END IF;
END;
$$;

CREATE TABLE users (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    name text NOT NULL CHECK (btrim(name) <> ''),
    email text NOT NULL CHECK (email = btrim(email) AND email <> ''),
    email_verified_at timestamptz,
    password_hash text,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX users_email_unique ON users (lower(email));

CREATE TABLE organizations (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    name text NOT NULL CHECK (btrim(name) <> ''),
    timezone text NOT NULL DEFAULT 'Europe/Moscow',
    status text NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'pending_deletion')),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    deletion_requested_at timestamptz
);

CREATE TABLE memberships (
    organization_id uuid NOT NULL REFERENCES organizations,
    user_id uuid NOT NULL REFERENCES users,
    role text NOT NULL CHECK (role IN ('owner', 'admin', 'operator', 'viewer')),
    PRIMARY KEY (organization_id, user_id),
    -- Only owner rows participate in the reverse foreign key.
    owned_organization_id uuid GENERATED ALWAYS AS (
        CASE WHEN role = 'owner' THEN organization_id END
    ) STORED UNIQUE
);
-- Permit creation and ownership transfer within one transaction.
ALTER TABLE organizations ADD CONSTRAINT organization_requires_owner
    FOREIGN KEY (id) REFERENCES memberships (owned_organization_id)
    DEFERRABLE INITIALLY DEFERRED;

INSERT INTO users (email, name)
SELECT DISTINCT lower(owner_email), owner_name FROM pg_temp.identity_owners;
INSERT INTO organizations (id, name)
SELECT organization_id, legacy_id FROM pg_temp.identity_owners;
INSERT INTO memberships (organization_id, user_id, role)
SELECT m.organization_id, u.id, 'owner'
FROM pg_temp.identity_owners m JOIN users u ON u.email = lower(m.owner_email);

CREATE FUNCTION pg_temp.organization_uuid(text) RETURNS uuid
LANGUAGE sql STABLE AS $$
    SELECT organization_id FROM pg_temp.identity_owners WHERE legacy_id = $1
$$;

ALTER TABLE voice_turns DROP CONSTRAINT voice_turns_organization_id_session_id_fkey;
ALTER TABLE voice_calls DROP CONSTRAINT voice_calls_organization_id_graph_version_fkey;
-- The WHEN expression depends on the old column type. Keep the version trigger in place.
DROP TRIGGER immutable_call_configuration ON voice_calls;

ALTER TABLE voice_scenario_versions
    ALTER organization_id TYPE uuid USING pg_temp.organization_uuid(organization_id),
    ADD FOREIGN KEY (organization_id) REFERENCES organizations;
ALTER TABLE voice_calls
    ALTER organization_id TYPE uuid USING pg_temp.organization_uuid(organization_id),
    ADD FOREIGN KEY (organization_id) REFERENCES organizations,
    ADD FOREIGN KEY (organization_id, graph_version)
        REFERENCES voice_scenario_versions (organization_id, version);
ALTER TABLE voice_turns
    ALTER organization_id TYPE uuid USING pg_temp.organization_uuid(organization_id),
    ADD FOREIGN KEY (organization_id, session_id)
        REFERENCES voice_calls (organization_id, session_id);

CREATE TRIGGER immutable_call_configuration BEFORE UPDATE ON voice_calls
    FOR EACH ROW WHEN (
        OLD.organization_id IS DISTINCT FROM NEW.organization_id OR
        OLD.scenario_version IS DISTINCT FROM NEW.scenario_version OR
        OLD.scenario_variables IS DISTINCT FROM NEW.scenario_variables
    ) EXECUTE FUNCTION reject_voice_configuration_change();

DROP FUNCTION pg_temp.organization_uuid(text);
DROP TABLE pg_temp.identity_owners;
COMMIT;
