BEGIN;

ALTER TABLE organizations
    DROP CONSTRAINT organizations_status_check,
    ADD CHECK (status IN ('active','pending_deletion','cleanup_queued')),
    ADD CHECK ((status='active') = (deletion_requested_at IS NULL)),
    ADD COLUMN requires_owner uuid GENERATED ALWAYS AS (
        CASE WHEN status <> 'cleanup_queued' THEN id END
    ) STORED,
    DROP CONSTRAINT organization_requires_owner;
ALTER TABLE organizations ADD CONSTRAINT organization_requires_owner
    FOREIGN KEY (requires_owner) REFERENCES memberships(owned_organization_id)
    DEFERRABLE INITIALLY DEFERRED;
CREATE INDEX organizations_by_required_owner ON organizations(requires_owner);

CREATE TABLE ownership_transfers (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id uuid NOT NULL REFERENCES organizations,
    -- Historical IDs survive membership changes.
    sender_id uuid NOT NULL,
    recipient_id uuid NOT NULL CHECK (recipient_id <> sender_id),
    expires_at timestamptz NOT NULL,
    closed_at timestamptz
);
CREATE UNIQUE INDEX current_transfer ON ownership_transfers(organization_id) WHERE closed_at IS NULL;
ALTER TABLE ownership_transfers ENABLE ROW LEVEL SECURITY;
CREATE POLICY organization_scope ON ownership_transfers TO voice_app
    USING (organization_id=nullif(current_setting('app.organization_id',true),'')::uuid);
GRANT SELECT, INSERT, UPDATE(closed_at) ON ownership_transfers TO voice_app;

CREATE OR REPLACE FUNCTION my_organizations()
RETURNS TABLE(id uuid, name text, timezone text, role text, status text)
LANGUAGE sql STABLE SECURITY DEFINER SET search_path = pg_catalog AS $$
    SELECT o.id,o.name,o.timezone,m.role,o.status
    FROM public.memberships m JOIN public.organizations o ON o.id=m.organization_id
    WHERE m.user_id=nullif(current_setting('app.user_id',true),'')::uuid
      AND nullif(current_setting('app.organization_id',true),'') IS NULL
      AND (o.status='active' OR (m.role='owner' AND o.status='pending_deletion'))
$$;

CREATE TABLE organization_cleanup_jobs (
    organization_id uuid PRIMARY KEY REFERENCES organizations,
    queued_at timestamptz NOT NULL
);
ALTER TABLE organization_cleanup_jobs ENABLE ROW LEVEL SECURITY;
CREATE POLICY organization_scope ON organization_cleanup_jobs TO voice_app
    USING (organization_id=nullif(current_setting('app.organization_id',true),'')::uuid);
GRANT INSERT ON organization_cleanup_jobs TO voice_app;
CREATE POLICY cleanup_event ON organization_events FOR INSERT TO voice_app
    WITH CHECK (organization_id=nullif(current_setting('app.organization_id',true),'')::uuid
                AND actor_id IS NULL AND action='queue_cleanup'
                AND nullif(current_setting('app.user_id',true),'') IS NULL);

-- Discover and lock one due tenant before entering its transaction-local scope.
CREATE INDEX pending_deletions ON organizations(deletion_requested_at,id) WHERE status='pending_deletion';
CREATE FUNCTION next_deletion(cutoff timestamptz) RETURNS uuid
LANGUAGE sql SECURITY DEFINER SET search_path = pg_catalog AS $$
    SELECT id FROM public.organizations
    WHERE status='pending_deletion' AND deletion_requested_at <= cutoff
    ORDER BY deletion_requested_at,id LIMIT 1 FOR UPDATE SKIP LOCKED
$$;
REVOKE ALL ON FUNCTION next_deletion(timestamptz) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION next_deletion(timestamptz) TO voice_app;

-- Admissions are also provisioned directly by trusted SQL clients.
CREATE FUNCTION check_call_admission() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF TG_OP='UPDATE' AND NEW.revoked THEN
        RETURN NEW;
    END IF;
    PERFORM FROM public.organizations WHERE id=NEW.organization_id AND status='active' FOR SHARE;
    IF NOT FOUND THEN
        RAISE EXCEPTION 'organization unavailable for calls' USING ERRCODE='23514';
    END IF;
    RETURN NEW;
END;
$$;
CREATE TRIGGER active_organization BEFORE INSERT OR UPDATE OF admission, expires_at, revoked ON voice_calls
    FOR EACH ROW EXECUTE FUNCTION check_call_admission();

COMMIT;
