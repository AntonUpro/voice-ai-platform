BEGIN;

CREATE POLICY read_audit ON organization_events FOR SELECT TO voice_app
    USING (organization_id = nullif(current_setting('app.organization_id',true),'')::uuid
        AND EXISTS (
            SELECT FROM memberships m JOIN organizations o ON o.id=m.organization_id
            WHERE m.organization_id=organization_events.organization_id
              AND m.user_id=nullif(current_setting('app.user_id',true),'')::uuid
              AND m.role IN ('owner','admin') AND o.status='active'
        ));
GRANT SELECT ON organization_events TO voice_app;
CREATE INDEX organization_events_by_actor ON organization_events(actor_id);

-- The memberships FK prevents deleting an account before all memberships end.
CREATE POLICY delete_self ON users FOR DELETE TO voice_app
    USING (id=nullif(current_setting('app.user_id',true),'')::uuid);
GRANT DELETE ON users TO voice_app;

COMMIT;
