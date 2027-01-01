BEGIN;
SET LOCAL app.organization_id = '11111111-1111-4111-8111-111111111111';
INSERT INTO scenarios (organization_id,title,template_id)
VALUES (current_setting('app.organization_id')::uuid,'Shop','order-confirmation') RETURNING id AS scenario_id \gset
INSERT INTO scenario_drafts (organization_id,scenario_id,graph)
VALUES (current_setting('app.organization_id')::uuid, :'scenario_id','{}');
DO $$
BEGIN
    IF (SELECT count(*) FROM scenarios) <> 1 OR (SELECT count(*) FROM scenario_drafts) <> 1 THEN
        RAISE EXCEPTION 'missing own scenario';
    END IF;
END $$;
COMMIT;

BEGIN;
SET LOCAL app.organization_id = '22222222-2222-4222-8222-222222222222';
DO $$
BEGIN
    IF EXISTS (SELECT FROM scenarios) OR EXISTS (SELECT FROM scenario_drafts) THEN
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
END $$;
ROLLBACK;

DO $$
BEGIN
    IF EXISTS (SELECT FROM scenarios) OR EXISTS (SELECT FROM scenario_drafts) THEN
        RAISE EXCEPTION 'scenario visible outside organization scope';
    END IF;
END $$;
