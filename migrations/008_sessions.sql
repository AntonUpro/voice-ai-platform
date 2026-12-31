BEGIN;

CREATE TABLE user_sessions (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id uuid NOT NULL REFERENCES users ON DELETE CASCADE,
    token_hash bytea NOT NULL UNIQUE,
    device text NOT NULL,
    browser text NOT NULL,
    created_at timestamptz NOT NULL,
    last_active_at timestamptz NOT NULL
);
CREATE INDEX user_sessions_account ON user_sessions(user_id, last_active_at DESC);

CREATE TABLE session_events (
    user_id uuid REFERENCES users ON DELETE SET NULL,
    session_id uuid,
    occurred_at timestamptz NOT NULL,
    action text NOT NULL CHECK (action IN ('login','logout','logout_all','revoke_session','update_profile')),
    success boolean NOT NULL
);
CREATE INDEX failed_logins ON session_events(user_id, occurred_at) WHERE action='login' AND NOT success;

-- Login and session operations lock the account first. A separate statement
-- after the lock sees changes committed while waiting, including revocations.
CREATE FUNCTION lock_login(address text)
RETURNS TABLE(account uuid, digest text, verified boolean)
LANGUAGE sql SECURITY DEFINER SET search_path = pg_catalog AS $$
    SELECT id, password_hash, email_verified_at IS NOT NULL
    FROM public.users WHERE lower(email)=lower(address) AND password_hash IS NOT NULL
    FOR UPDATE
$$;

CREATE FUNCTION lock_session(digest bytea) RETURNS uuid
LANGUAGE sql SECURITY DEFINER SET search_path = pg_catalog AS $$
    SELECT u.id FROM public.users u JOIN public.user_sessions s ON s.user_id=u.id
    WHERE s.token_hash=digest AND u.email_verified_at IS NOT NULL FOR UPDATE OF u
$$;
REVOKE ALL ON FUNCTION lock_login(text), lock_session(bytea) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION lock_login(text), lock_session(bytea) TO voice_app;

ALTER TABLE user_sessions ENABLE ROW LEVEL SECURITY;
ALTER TABLE session_events ENABLE ROW LEVEL SECURITY;
CREATE POLICY own_sessions ON user_sessions TO voice_app
    USING (user_id=nullif(current_setting('app.user_id',true),'')::uuid);
CREATE POLICY own_session_events ON session_events TO voice_app
    USING (user_id=nullif(current_setting('app.user_id',true),'')::uuid);
CREATE POLICY rename_self ON users FOR UPDATE TO voice_app
    USING (id=nullif(current_setting('app.user_id',true),'')::uuid);
GRANT SELECT, INSERT, DELETE, UPDATE(last_active_at) ON user_sessions TO voice_app;
GRANT SELECT, INSERT ON session_events TO voice_app;
GRANT UPDATE(name,updated_at) ON users TO voice_app;
COMMIT;
