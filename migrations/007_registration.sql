BEGIN;

CREATE TABLE registration_limits (
    ip_hash bytea PRIMARY KEY,
    attempts timestamptz[] NOT NULL
);
GRANT SELECT, INSERT, UPDATE (attempts) ON registration_limits TO voice_app;

CREATE TABLE email_verifications (
    user_id uuid PRIMARY KEY REFERENCES users ON DELETE CASCADE,
    token_hash bytea UNIQUE NOT NULL,
    expires_at timestamptz NOT NULL
);

CREATE TABLE registration_events (
    user_id uuid REFERENCES users ON DELETE SET NULL,
    action text NOT NULL CHECK (action IN ('register', 'resend_verification', 'verify_email')),
    occurred_at timestamptz NOT NULL DEFAULT now()
);
GRANT INSERT (user_id, action) ON registration_events TO voice_app;

-- Keep password hashes and verification records inaccessible to voice_app.
-- Both issuance paths lock the user before replacing the token.
CREATE FUNCTION issue_verification(address text, display_name text, password_digest text,
                                   digest bytea, deadline timestamptz)
RETURNS uuid LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog AS $$
DECLARE account uuid;
BEGIN
    IF password_digest IS NULL THEN
        SELECT id INTO account FROM public.users
        WHERE lower(email) = lower(address) AND email_verified_at IS NULL AND password_hash IS NOT NULL
        FOR UPDATE;
    ELSE
        INSERT INTO public.users (email, name, password_hash) VALUES (address, display_name, password_digest)
        ON CONFLICT (lower(email)) DO NOTHING RETURNING id INTO account;
    END IF;
    IF account IS NOT NULL THEN
        INSERT INTO public.email_verifications (user_id, token_hash, expires_at)
        VALUES (account, digest, deadline)
        ON CONFLICT (user_id) DO UPDATE SET token_hash = excluded.token_hash, expires_at = excluded.expires_at;
    END IF;
    RETURN account;
END;
$$;

CREATE FUNCTION verify_email(digest bytea, checked_at timestamptz)
RETURNS uuid LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog AS $$
DECLARE account uuid;
BEGIN
    SELECT u.id INTO account FROM public.users u
    JOIN public.email_verifications v ON u.id = v.user_id
    WHERE v.token_hash = digest AND u.email_verified_at IS NULL FOR UPDATE OF u;
    -- Recheck after waiting for concurrent issuance or consumption.
    DELETE FROM public.email_verifications
    WHERE user_id = account AND token_hash = digest AND expires_at > checked_at;
    IF NOT FOUND THEN RETURN NULL; END IF;
    UPDATE public.users SET email_verified_at = checked_at, updated_at = checked_at WHERE id = account;
    RETURN account;
END;
$$;

REVOKE ALL ON FUNCTION issue_verification(text,text,text,bytea,timestamptz), verify_email(bytea,timestamptz) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION issue_verification(text,text,text,bytea,timestamptz), verify_email(bytea,timestamptz) TO voice_app;

-- Legacy profiles without credentials remain available for migration.
ALTER POLICY own_profile ON users USING (
    id = nullif(current_setting('app.user_id', true), '')::uuid
    AND (password_hash IS NULL OR email_verified_at IS NOT NULL)
);
COMMIT;
