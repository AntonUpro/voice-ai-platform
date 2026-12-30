BEGIN;

-- Global delivery infrastructure. The limiter never stores a message or a token.
CREATE TABLE mail_limits (
    recipient_hash bytea NOT NULL,
    action text NOT NULL,
    requested_at timestamptz NOT NULL,
    PRIMARY KEY (recipient_hash, action)
);
CREATE TABLE mail_outbox (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    recipient text,
    subject text,
    body text,
    created_at timestamptz NOT NULL,
    available_at timestamptz NOT NULL,
    attempts integer NOT NULL DEFAULT 0,
    sent_at timestamptz,
    failed_at timestamptz,
    CHECK (num_nonnulls(sent_at, failed_at) <= 1),
    CHECK (num_nonnulls(recipient, subject, body) =
        CASE WHEN sent_at IS NULL AND failed_at IS NULL THEN 3 ELSE 0 END)
);
CREATE INDEX mail_due ON mail_outbox (available_at, id)
    WHERE sent_at IS NULL AND failed_at IS NULL;

GRANT SELECT, INSERT, UPDATE (requested_at) ON mail_limits TO voice_app;
GRANT INSERT (recipient, subject, body, created_at, available_at), SELECT,
    UPDATE (recipient, subject, body, available_at, attempts, sent_at, failed_at)
    ON mail_outbox TO voice_app;

ALTER TABLE mail_outbox ENABLE ROW LEVEL SECURITY;
CREATE POLICY enqueue ON mail_outbox FOR INSERT TO voice_app WITH CHECK (true);
CREATE POLICY dispatch_read ON mail_outbox FOR SELECT TO voice_app
    USING (current_setting('app.mail_dispatch', true) = 'on');
CREATE POLICY dispatch_update ON mail_outbox FOR UPDATE TO voice_app
    USING (current_setting('app.mail_dispatch', true) = 'on');

COMMIT;
