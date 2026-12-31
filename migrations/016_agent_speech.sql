-- Existing drafts have no selected provider until an editor chooses one.
ALTER TABLE agent_drafts ADD COLUMN speech jsonb;
