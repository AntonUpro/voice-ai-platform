BEGIN;

-- Roles are cluster-wide. Credentials are provisioned separately.
DO $$
BEGIN
    IF NOT EXISTS (SELECT FROM pg_roles WHERE rolname = 'voice_app') THEN
        CREATE ROLE voice_app LOGIN NOSUPERUSER NOBYPASSRLS;
    END IF;
    IF EXISTS (
        SELECT FROM pg_roles r WHERE rolname = 'voice_app' AND (
            rolsuper OR rolbypassrls OR rolcreaterole OR rolcreatedb OR rolreplication
            OR EXISTS (SELECT FROM pg_auth_members WHERE member = r.oid)
            OR EXISTS (SELECT FROM pg_class WHERE relowner = r.oid AND relnamespace = current_schema()::regnamespace)
        )
    ) THEN
        RAISE EXCEPTION 'voice_app must be an unprivileged application role';
    END IF;
END;
$$;

GRANT USAGE ON SCHEMA public TO voice_app;
GRANT SELECT (id, name, email) ON users TO voice_app;
GRANT SELECT, INSERT, UPDATE, DELETE ON organizations, memberships, voice_calls, voice_turns TO voice_app;
GRANT SELECT, INSERT ON voice_scenario_versions TO voice_app;

ALTER TABLE organizations ENABLE ROW LEVEL SECURITY;
ALTER TABLE memberships ENABLE ROW LEVEL SECURITY;
ALTER TABLE voice_calls ENABLE ROW LEVEL SECURITY;
ALTER TABLE voice_turns ENABLE ROW LEVEL SECURITY;
ALTER TABLE voice_scenario_versions ENABLE ROW LEVEL SECURITY;
ALTER TABLE users ENABLE ROW LEVEL SECURITY;

-- FOR ALL also uses USING for WITH CHECK on new and updated rows.
CREATE POLICY organization_scope ON organizations FOR ALL TO voice_app
    USING (id = nullif(current_setting('app.organization_id', true), '')::uuid);
CREATE POLICY organization_scope ON memberships FOR ALL TO voice_app
    USING (organization_id = nullif(current_setting('app.organization_id', true), '')::uuid);
CREATE POLICY organization_scope ON voice_calls FOR ALL TO voice_app
    USING (organization_id = nullif(current_setting('app.organization_id', true), '')::uuid);
CREATE POLICY organization_scope ON voice_turns FOR ALL TO voice_app
    USING (organization_id = nullif(current_setting('app.organization_id', true), '')::uuid);
CREATE POLICY organization_scope ON voice_scenario_versions FOR ALL TO voice_app
    USING (organization_id = nullif(current_setting('app.organization_id', true), '')::uuid);

CREATE POLICY own_profile ON users FOR SELECT TO voice_app
    USING (id = nullif(current_setting('app.user_id', true), '')::uuid);
CREATE POLICY own_memberships ON memberships FOR SELECT TO voice_app
    USING (user_id = nullif(current_setting('app.user_id', true), '')::uuid
           AND nullif(current_setting('app.organization_id', true), '') IS NULL);

COMMIT;
