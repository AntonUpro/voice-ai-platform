-- Run on the disposable acceptance database under the application role.
BEGIN;
SET LOCAL app.organization_id = '11111111-1111-4111-8111-111111111111';
INSERT INTO agents (organization_id,title)
VALUES (current_setting('app.organization_id')::uuid,'Shop') RETURNING id AS agent_id \gset
INSERT INTO agent_drafts (organization_id,agent_id,name)
VALUES (current_setting('app.organization_id')::uuid, :'agent_id', 'Анна');
INSERT INTO agent_versions (organization_id,agent_id,number,revision,configuration,author_name)
VALUES (current_setting('app.organization_id')::uuid, :'agent_id', 1, 1, '{"Name":"Анна"}', 'Pilot');
UPDATE agents SET published_number=1 WHERE id=:'agent_id';
INSERT INTO testing_model_usage (organization_id,purpose,model,unit,quantity)
VALUES (current_setting('app.organization_id')::uuid,'voice_preview','silero-v5-6-ru','character',5);
DO $$
BEGIN
    IF (SELECT count(*) FROM agent_versions) <> 1 OR
       has_table_privilege('agent_versions','UPDATE, DELETE, TRUNCATE') THEN
        RAISE EXCEPTION 'missing or mutable publication';
    END IF;
    BEGIN
        UPDATE agents SET published_number=2;
        RAISE EXCEPTION 'missing version accepted';
    EXCEPTION WHEN foreign_key_violation THEN NULL;
    END;
    IF (SELECT count(*) FROM testing_limits) <> 1 OR (SELECT count(*) FROM testing_model_usage) <> 1 THEN
        RAISE EXCEPTION 'missing own testing data';
    END IF;
    IF (SELECT count(*) FROM agents) <> 1 OR (SELECT count(*) FROM agent_drafts) <> 1 THEN
        RAISE EXCEPTION 'missing own agent';
    END IF;
END $$;
COMMIT;

BEGIN;
SET LOCAL app.organization_id = '22222222-2222-4222-8222-222222222222';
DO $$
BEGIN
    IF EXISTS (SELECT FROM testing_limits) OR EXISTS (SELECT FROM testing_model_usage) THEN
        RAISE EXCEPTION 'testing data outside organization scope';
    END IF;
    IF EXISTS (SELECT FROM agent_versions) OR EXISTS (SELECT FROM agents) OR EXISTS (SELECT FROM agent_drafts) THEN
        RAISE EXCEPTION 'foreign agent visible';
    END IF;
    UPDATE agent_drafts SET name='Other';
    IF FOUND THEN RAISE EXCEPTION 'foreign draft changed'; END IF;
    BEGIN
        INSERT INTO agents (organization_id,title) VALUES ('11111111-1111-4111-8111-111111111111','Other');
        RAISE EXCEPTION 'foreign insert allowed';
    EXCEPTION WHEN insufficient_privilege THEN NULL;
    END;
END $$;
ROLLBACK;

DO $$
BEGIN
    IF EXISTS (SELECT FROM testing_limits) OR EXISTS (SELECT FROM testing_model_usage) THEN
        RAISE EXCEPTION 'testing data outside organization scope';
    END IF;
    IF EXISTS (SELECT FROM agent_versions) OR EXISTS (SELECT FROM agents) OR EXISTS (SELECT FROM agent_drafts) THEN
        RAISE EXCEPTION 'agent visible outside organization scope';
    END IF;
END $$;
