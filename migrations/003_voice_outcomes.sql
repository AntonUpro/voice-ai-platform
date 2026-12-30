BEGIN;

-- Existing rows and older gateways have no dialogue metadata.
ALTER TABLE voice_calls
    ADD COLUMN dialogue_outcome text,
    ADD COLUMN terminal_node text,
    ADD CONSTRAINT voice_dialogue_result CHECK (
        CASE
            WHEN dialogue_outcome IS NULL THEN terminal_node IS NULL
            WHEN finished_at IS NULL THEN false
            WHEN dialogue_outcome = 'finish' THEN
                terminal_node IS NOT NULL AND btrim(terminal_node) <> ''
                AND intent IN ('yes', 'no', 'unknown')
            WHEN dialogue_outcome IN ('max_steps', 'max_clarifications') THEN
                terminal_node IS NULL AND intent = 'unknown'
            ELSE false
        END
    );

COMMIT;
