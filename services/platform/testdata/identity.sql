-- Local disposable database only. No login credentials.
BEGIN;
INSERT INTO users (id, name, email)
VALUES ('aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa', 'Pilot', 'pilot@example.invalid');
INSERT INTO organizations (id, name)
VALUES ('11111111-1111-4111-8111-111111111111', 'shop');
INSERT INTO memberships (organization_id, user_id, role)
VALUES ('11111111-1111-4111-8111-111111111111', 'aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa', 'owner');
COMMIT;
