-- The API cannot create a notification: POST /notifications/send is unreachable, because
-- its @PreAuthorize check reads a SecurityContext this application never fills in. Without
-- these rows the scenarios that mark and delete notifications would compare two "not
-- found" answers and prove nothing.
--
--   psql "$DATABASE_URL" -f parity/fixtures/notifications.sql
--
-- The recipients are the seeded people. Their Keycloak identifiers are the same on both
-- sides, because one Keycloak serves both services.

INSERT INTO notifications (id, created_at, updated_at, keycloak_id, message, type, read)
SELECT 9101, '2026-09-18 09:00:00', '2026-09-18 09:00:00', keycloak_id,
       'Parity notification, unread', 'WARNING', false
FROM (SELECT DISTINCT keycloak_id FROM notifications WHERE keycloak_id IS NOT NULL LIMIT 1) AS recipient
ON CONFLICT (id) DO NOTHING;

INSERT INTO notifications (id, created_at, updated_at, keycloak_id, message, type, read)
SELECT 9102, '2026-09-18 09:01:00', '2026-09-18 09:01:00', keycloak_id,
       'Parity notification, also unread', 'INFO', false
FROM (SELECT DISTINCT keycloak_id FROM notifications WHERE keycloak_id IS NOT NULL LIMIT 1) AS recipient
ON CONFLICT (id) DO NOTHING;

INSERT INTO notifications (id, created_at, updated_at, keycloak_id, message, type, read)
SELECT 9103, '2026-09-18 09:02:00', '2026-09-18 09:02:00', keycloak_id,
       'Parity notification, already read', 'SUCCESS', true
FROM (SELECT DISTINCT keycloak_id FROM notifications WHERE keycloak_id IS NOT NULL LIMIT 1) AS recipient
ON CONFLICT (id) DO NOTHING;
