ALTER TABLE agent_drafts
    ADD COLUMN allow_interruption boolean NOT NULL DEFAULT true,
    ADD COLUMN response_timeout_seconds integer NOT NULL DEFAULT 15 CHECK (response_timeout_seconds BETWEEN 1 AND 60),
    ADD COLUMN max_duration_minutes integer NOT NULL DEFAULT 5 CHECK (max_duration_minutes BETWEEN 1 AND 60),
    ADD COLUMN classification_context text NOT NULL DEFAULT '' CHECK (char_length(classification_context) <= 4096);
