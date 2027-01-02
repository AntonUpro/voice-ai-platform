BEGIN;

ALTER TABLE agents ADD COLUMN archived boolean NOT NULL DEFAULT false
    CHECK (NOT archived OR published_number IS NOT NULL);
ALTER TABLE scenarios ADD COLUMN archived boolean NOT NULL DEFAULT false
    CHECK (NOT archived OR published_number IS NOT NULL);

-- Drafts cascade. Foreign keys from immutable versions protect their parents.
GRANT DELETE ON agents, scenarios TO voice_app;

COMMIT;
