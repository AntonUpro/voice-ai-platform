ALTER TABLE scenario_drafts
    ADD COLUMN variables jsonb NOT NULL DEFAULT '[]'
    CHECK (jsonb_array_length(variables) <= 100);
