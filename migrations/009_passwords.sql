BEGIN;

CREATE TABLE password_reset_limits (
    address_hash bytea PRIMARY KEY,
    attempts timestamptz[] NOT NULL
);
GRANT SELECT, INSERT, UPDATE(attempts) ON password_reset_limits TO voice_app;

CREATE TABLE password_resets (
    user_id uuid PRIMARY KEY REFERENCES users ON DELETE CASCADE,
    token_hash bytea UNIQUE NOT NULL,
    expires_at timestamptz NOT NULL
);

ALTER TABLE session_events DROP CONSTRAINT session_events_action_check;
ALTER TABLE session_events ADD CHECK (action IN (
    'login','logout','logout_all','revoke_session','update_profile',
    'request_password_reset','reset_password','change_password'
));

CREATE FUNCTION issue_password_reset(address text, digest bytea, requested_at timestamptz, deadline timestamptz)
RETURNS uuid LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog AS $$
DECLARE account uuid;
BEGIN
    SELECT id INTO account FROM public.users
    WHERE lower(email)=lower(address) AND password_hash IS NOT NULL FOR UPDATE;
    IF account IS NOT NULL THEN
        INSERT INTO public.password_resets VALUES (account,digest,deadline)
        ON CONFLICT (user_id) DO UPDATE SET token_hash=excluded.token_hash, expires_at=excluded.expires_at;
        INSERT INTO public.session_events(user_id,occurred_at,action,success)
        VALUES (account,requested_at,'request_password_reset',true);
    END IF;
    RETURN account;
END;
$$;

-- Serialize with login, session operations and replacement of an outstanding link.
CREATE FUNCTION lock_password_reset(digest bytea) RETURNS uuid
LANGUAGE sql SECURITY DEFINER SET search_path = pg_catalog AS $$
    SELECT u.id FROM public.users u JOIN public.password_resets r ON r.user_id=u.id
    WHERE r.token_hash=digest FOR UPDATE OF u
$$;

CREATE FUNCTION reset_password(digest bytea, checked_at timestamptz, replacement text)
RETURNS uuid LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog AS $$
DECLARE account uuid;
BEGIN
    DELETE FROM public.password_resets WHERE token_hash=digest AND expires_at>checked_at
    RETURNING user_id INTO account;
    IF account IS NOT NULL THEN
        UPDATE public.users SET password_hash=replacement, updated_at=checked_at WHERE id=account;
        DELETE FROM public.user_sessions WHERE user_id=account;
    END IF;
    RETURN account;
END;
$$;

CREATE FUNCTION change_password(previous text, replacement text, changed_at timestamptz)
RETURNS uuid LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog AS $$
DECLARE account uuid;
BEGIN
    UPDATE public.users SET password_hash=replacement, updated_at=changed_at
    WHERE id=nullif(current_setting('app.user_id',true),'')::uuid AND password_hash=previous
    RETURNING id INTO account;
    DELETE FROM public.password_resets WHERE user_id=account;
    RETURN account;
END;
$$;

REVOKE ALL ON FUNCTION issue_password_reset(text,bytea,timestamptz,timestamptz), lock_password_reset(bytea),
    reset_password(bytea,timestamptz,text), change_password(text,text,timestamptz) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION issue_password_reset(text,bytea,timestamptz,timestamptz), lock_password_reset(bytea),
    reset_password(bytea,timestamptz,text), change_password(text,text,timestamptz) TO voice_app;
COMMIT;
