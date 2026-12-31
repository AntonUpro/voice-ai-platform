BEGIN;

-- Cleanup may lag behind the restoration deadline. Keep ownership intact
-- until cleanup, but only offer organizations the owner can still restore.
CREATE FUNCTION my_organizations(deleted_after timestamptz)
RETURNS TABLE(id uuid, name text, timezone text, role text, status text)
LANGUAGE sql STABLE SECURITY DEFINER SET search_path = pg_catalog AS $$
    SELECT o.id,o.name,o.timezone,m.role,o.status
    FROM public.memberships m JOIN public.organizations o ON o.id=m.organization_id
    WHERE m.user_id=nullif(current_setting('app.user_id',true),'')::uuid
      AND nullif(current_setting('app.organization_id',true),'') IS NULL
      AND (o.status='active' OR (m.role='owner' AND o.status='pending_deletion'
           AND o.deletion_requested_at > deleted_after))
$$;
REVOKE ALL ON FUNCTION my_organizations(timestamptz) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION my_organizations(timestamptz) TO voice_app;

COMMIT;
