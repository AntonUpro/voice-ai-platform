-- source holds editor text that is not a usable graph yet. graph keeps the
-- last usable one. editor holds metadata that the graph validator never sees.
ALTER TABLE scenario_drafts
    ADD COLUMN source text CHECK (octet_length(source) <= 1048576),
    ADD COLUMN editor jsonb NOT NULL DEFAULT '{}'
    CHECK (jsonb_typeof(editor) = 'object' AND octet_length(editor::text) <= 1048576);
