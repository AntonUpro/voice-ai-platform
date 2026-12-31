BEGIN;

CREATE INDEX memberships_by_user ON memberships(user_id, organization_id);

-- Before selecting a tenant, expose only the current user's organization summaries.
CREATE FUNCTION my_organizations()
RETURNS TABLE(id uuid, name text, timezone text, role text, status text)
LANGUAGE sql STABLE SECURITY DEFINER SET search_path = pg_catalog AS $$
    SELECT o.id, o.name, o.timezone, m.role, o.status
    FROM public.memberships m JOIN public.organizations o ON o.id=m.organization_id
    WHERE m.user_id=nullif(current_setting('app.user_id', true),'')::uuid
      AND nullif(current_setting('app.organization_id', true),'') IS NULL
      AND o.status='active'
$$;
REVOKE ALL ON FUNCTION my_organizations() FROM PUBLIC;
GRANT EXECUTE ON FUNCTION my_organizations() TO voice_app;

CREATE TABLE organization_events (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id uuid NOT NULL REFERENCES organizations,
    actor_id uuid REFERENCES users ON DELETE SET NULL,
    action text NOT NULL,
    object_type text NOT NULL,
    object_id uuid NOT NULL,
    occurred_at timestamptz NOT NULL,
    success boolean NOT NULL
);
CREATE INDEX organization_events_timeline ON organization_events(organization_id, occurred_at DESC, id);
ALTER TABLE organization_events ENABLE ROW LEVEL SECURITY;
CREATE POLICY record_event ON organization_events FOR INSERT TO voice_app
    WITH CHECK (organization_id=nullif(current_setting('app.organization_id',true),'')::uuid
            AND actor_id=nullif(current_setting('app.user_id',true),'')::uuid);
GRANT INSERT ON organization_events TO voice_app;

COMMIT;
