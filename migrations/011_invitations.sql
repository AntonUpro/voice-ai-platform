BEGIN;

-- Each delivery gets a new ID and token. Closed rows still count toward the daily limit.
CREATE TABLE invitations (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id uuid NOT NULL REFERENCES organizations,
    sender_id uuid REFERENCES users ON DELETE SET NULL,
    email text NOT NULL CHECK (email = lower(btrim(email)) AND email <> ''),
    role text NOT NULL CHECK (role IN ('admin','operator','viewer')),
    token_hash bytea NOT NULL UNIQUE,
    sent_at timestamptz NOT NULL,
    expires_at timestamptz NOT NULL CHECK (expires_at > sent_at),
    closed_at timestamptz
);
CREATE UNIQUE INDEX pending_invitation ON invitations(email, organization_id) WHERE closed_at IS NULL;
CREATE INDEX invitation_deliveries ON invitations(organization_id, sent_at);
CREATE INDEX invitations_by_sender ON invitations(organization_id, sender_id) WHERE closed_at IS NULL;
ALTER TABLE invitations ENABLE ROW LEVEL SECURITY;
CREATE POLICY organization_scope ON invitations TO voice_app
    USING (organization_id=nullif(current_setting('app.organization_id',true),'')::uuid);
GRANT SELECT, INSERT, UPDATE(closed_at) ON invitations TO voice_app;

-- Keep users private outside the directory of the selected organization.
CREATE FUNCTION organization_members()
RETURNS TABLE(user_id uuid, name text, email text, role text)
LANGUAGE sql STABLE SECURITY DEFINER SET search_path = pg_catalog AS $$
    SELECT u.id,u.name,u.email,m.role
    FROM public.memberships m JOIN public.users u ON u.id=m.user_id
    WHERE m.organization_id=nullif(current_setting('app.organization_id',true),'')::uuid
      AND EXISTS (SELECT FROM public.memberships actor
                  WHERE actor.organization_id=m.organization_id
                    AND actor.user_id=nullif(current_setting('app.user_id',true),'')::uuid
                    AND actor.role IN ('owner','admin'))
$$;

-- Before tenant selection expose invitations only to the verified recipient.
CREATE FUNCTION incoming_invitations()
RETURNS TABLE(id uuid, organization_id uuid, organization_name text, email text, role text, expires_at timestamptz)
LANGUAGE sql STABLE SECURITY DEFINER SET search_path = pg_catalog AS $$
    SELECT i.id,o.id,o.name,i.email,i.role,i.expires_at
    FROM public.users u JOIN public.invitations i ON i.email=lower(u.email)
    JOIN public.organizations o ON o.id=i.organization_id
    WHERE u.id=nullif(current_setting('app.user_id',true),'')::uuid
      AND nullif(current_setting('app.organization_id',true),'') IS NULL
      AND u.email_verified_at IS NOT NULL AND i.closed_at IS NULL AND o.status='active'
$$;
REVOKE ALL ON FUNCTION organization_members(), incoming_invitations() FROM PUBLIC;
GRANT EXECUTE ON FUNCTION organization_members(), incoming_invitations() TO voice_app;

COMMIT;
