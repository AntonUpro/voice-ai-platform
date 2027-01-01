ALTER TABLE voice_calls
    ADD COLUMN result_code text,
    ADD COLUMN result_name text,
    ADD CONSTRAINT voice_call_result CHECK (
        (result_code IS NULL AND result_name IS NULL)
        OR (terminal_node IS NOT NULL
            AND result_code IS NOT NULL AND btrim(result_code) <> ''
            AND result_name IS NOT NULL AND btrim(result_name) <> '')
    );
