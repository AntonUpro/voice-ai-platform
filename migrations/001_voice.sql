BEGIN;

-- A trusted call creator provisions the admission before connecting AudioSocket.
CREATE TABLE voice_calls (
    organization_id text NOT NULL,
    call_id text NOT NULL,
    admission uuid NOT NULL UNIQUE,
    expires_at timestamptz NOT NULL,
    revoked boolean NOT NULL DEFAULT false,
    scenario_version text NOT NULL CHECK (scenario_version <> ''),
    session_id text UNIQUE,
    owner_id text,
    pinned_version text,
    opened_at timestamptz,
    finished_at timestamptz,
    intent text,
    reason text,
    model_failed boolean,
    PRIMARY KEY (organization_id, call_id),
    UNIQUE (organization_id, session_id),
    CHECK (num_nonnulls(session_id, owner_id, pinned_version, opened_at) IN (0, 4)),
    CHECK (num_nonnulls(finished_at, intent, reason, model_failed) IN (0, 4)),
    CHECK (finished_at IS NULL OR opened_at IS NOT NULL)
);

CREATE TABLE voice_turns (
    organization_id text NOT NULL,
    session_id text NOT NULL,
    sequence bigint NOT NULL CHECK (sequence > 0),
    speaker text NOT NULL CHECK (speaker IN ('agent', 'caller')),
    body text NOT NULL,
    PRIMARY KEY (organization_id, session_id, sequence),
    FOREIGN KEY (organization_id, session_id)
        REFERENCES voice_calls (organization_id, session_id)
);

COMMIT;
