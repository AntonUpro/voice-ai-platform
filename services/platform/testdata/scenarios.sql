BEGIN;
SET LOCAL app.organization_id = '11111111-1111-4111-8111-111111111111';
INSERT INTO scenarios (organization_id,title,template_id)
VALUES (current_setting('app.organization_id')::uuid,'Shop','order-confirmation') RETURNING id AS scenario_id \gset
INSERT INTO scenario_drafts (organization_id,scenario_id,graph)
VALUES (current_setting('app.organization_id')::uuid, :'scenario_id','{}');
INSERT INTO voice_scenario_versions (organization_id,version,graph)
VALUES (current_setting('app.organization_id')::uuid, 'scenario-' || :'scenario_id' || '-v1', '{}');
INSERT INTO scenario_versions (organization_id,scenario_id,number,revision,graph_id,configuration,author_name)
VALUES (current_setting('app.organization_id')::uuid, :'scenario_id', 1, 1, 'scenario-' || :'scenario_id' || '-v1', '{}', 'Pilot');
UPDATE scenarios SET published_number=1 WHERE id=:'scenario_id';
DO $$
BEGIN
    IF (SELECT count(*) FROM scenarios) <> 1 OR (SELECT count(*) FROM scenario_drafts) <> 1 THEN
        RAISE EXCEPTION 'missing own scenario';
    END IF;
    IF (SELECT count(*) FROM scenario_versions) <> 1 OR
       has_table_privilege('scenario_versions','UPDATE, DELETE, TRUNCATE') THEN
        RAISE EXCEPTION 'missing or mutable release';
    END IF;
    BEGIN
        UPDATE scenarios SET published_number=2;
        RAISE EXCEPTION 'missing version accepted';
    EXCEPTION WHEN foreign_key_violation THEN NULL;
    END;
    -- A graph ID names one graph in the organization.
    BEGIN
        INSERT INTO scenarios (organization_id,title,template_id)
        VALUES (current_setting('app.organization_id')::uuid,'Second','order-confirmation');
        INSERT INTO scenario_versions (organization_id,scenario_id,number,revision,graph_id,configuration,author_name)
        SELECT organization_id, id, 1, 1, (SELECT graph_id FROM scenario_versions), '{}', 'Pilot' FROM scenarios WHERE title='Second';
        RAISE EXCEPTION 'shared graph ID accepted';
    EXCEPTION WHEN unique_violation THEN NULL;
    END;
    -- A release needs the graph the voice path reads.
    BEGIN
        INSERT INTO scenarios (organization_id,title,template_id)
        VALUES (current_setting('app.organization_id')::uuid,'Second','order-confirmation');
        INSERT INTO scenario_versions (organization_id,scenario_id,number,revision,graph_id,configuration,author_name)
        SELECT organization_id, id, 1, 1, 'unknown', '{}', 'Pilot' FROM scenarios WHERE title='Second';
        RAISE EXCEPTION 'release without a voice graph accepted';
    EXCEPTION WHEN foreign_key_violation THEN NULL;
    END;
END $$;
COMMIT;

BEGIN;
SET LOCAL app.organization_id = '22222222-2222-4222-8222-222222222222';
DO $$
BEGIN
    IF EXISTS (SELECT FROM scenarios) OR EXISTS (SELECT FROM scenario_drafts) OR EXISTS (SELECT FROM scenario_versions) THEN
        RAISE EXCEPTION 'foreign scenario visible';
    END IF;
    UPDATE scenario_drafts SET graph='{}';
    IF FOUND THEN RAISE EXCEPTION 'foreign scenario draft changed'; END IF;
    BEGIN
        INSERT INTO scenarios (organization_id,title,template_id)
        VALUES ('11111111-1111-4111-8111-111111111111','Other','order-confirmation');
        RAISE EXCEPTION 'foreign insert allowed';
    EXCEPTION WHEN insufficient_privilege THEN NULL;
    END;
    BEGIN
        INSERT INTO scenario_versions (organization_id,scenario_id,number,revision,graph_id,configuration,author_name)
        VALUES ('11111111-1111-4111-8111-111111111111', gen_random_uuid(), 1, 1, 'foreign', '{}', 'Other');
        RAISE EXCEPTION 'foreign release allowed';
    EXCEPTION WHEN insufficient_privilege THEN NULL;
    END;
END $$;
ROLLBACK;

DO $$
BEGIN
    IF EXISTS (SELECT FROM scenarios) OR EXISTS (SELECT FROM scenario_drafts) OR EXISTS (SELECT FROM scenario_versions) THEN
        RAISE EXCEPTION 'scenario visible outside organization scope';
    END IF;
END $$;

-- Under voice_app, both references must include the organization.
BEGIN;
SET LOCAL app.organization_id = '11111111-1111-4111-8111-111111111111';
INSERT INTO scenario_links
SELECT s.organization_id,a.id,s.id,true FROM scenarios s JOIN agents a USING (organization_id);
DO $$
DECLARE
    link scenario_links;
    other_id uuid;
    other_org uuid := '22222222-2222-4222-8222-222222222222';
    local_agent uuid;
    local_scenario uuid;
BEGIN
    SELECT * INTO STRICT link FROM scenario_links;
    INSERT INTO scenarios(organization_id,title,template_id)
    VALUES (link.organization_id,'Other','custom') RETURNING id INTO other_id;
    BEGIN
        INSERT INTO scenario_links VALUES (link.organization_id,link.agent_id,other_id,true);
        RAISE EXCEPTION 'second default accepted';
    EXCEPTION WHEN unique_violation THEN NULL;
    END;
    PERFORM set_config('app.organization_id','22222222-2222-4222-8222-222222222222',true);
    IF EXISTS (SELECT FROM scenario_links) THEN RAISE EXCEPTION 'foreign link visible'; END IF;
    BEGIN
        INSERT INTO scenario_links VALUES (link.organization_id,link.agent_id,other_id,false);
        RAISE EXCEPTION 'foreign link accepted';
    EXCEPTION WHEN insufficient_privilege THEN NULL;
    END;
    INSERT INTO agents(organization_id,title) VALUES (other_org,'Local') RETURNING id INTO local_agent;
    INSERT INTO scenarios(organization_id,title,template_id) VALUES (other_org,'Local','custom') RETURNING id INTO local_scenario;
    BEGIN
        INSERT INTO scenario_links VALUES (other_org,local_agent,link.scenario_id,false);
        RAISE EXCEPTION 'foreign scenario accepted';
    EXCEPTION WHEN foreign_key_violation THEN NULL;
    END;
    BEGIN
        INSERT INTO scenario_links VALUES (other_org,link.agent_id,local_scenario,false);
        RAISE EXCEPTION 'foreign agent accepted';
    EXCEPTION WHEN foreign_key_violation THEN NULL;
    END;
END $$;
ROLLBACK;
