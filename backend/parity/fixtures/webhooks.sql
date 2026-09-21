-- The seed script creates no webhooks, so the webhook scenarios would compare two empty
-- answers and prove nothing. These rows give them something to read. The configuration is
-- switched off, so it never fires on its own; the address points at the receiver in the
-- compose file, which the test endpoint really does post to.
--
--   psql "$DATABASE_URL" -f parity/fixtures/webhooks.sql

INSERT INTO webhook_configs
    (id, name, url, event_type, enabled, resource_id, resource_type_id, secret, site_id,
     include_sub_resources, max_retries, retry_delay_seconds, created_at, updated_at)
VALUES
    (9001, 'parity webhook', 'http://webhook-receiver/hook', 'ALL', false, 1, NULL, 'parity-secret',
     '3b5d97ab-03fb-488c-b41e-11f9748c8434', true, 3, 60, '2026-09-18 10:00:00', '2026-09-18 10:00:00')
ON CONFLICT (id) DO NOTHING;

INSERT INTO webhook_logs
    (id, webhook_id, resource_id, event_type, payload, status_code, response, success,
     retry_count, next_retry_at, created_at, updated_at)
VALUES
    (9001, 9001, 1, 'EVENT_CREATED', '{"eventId":1}', 200, 'ok', true, 0, NULL,
     '2026-09-18 10:01:00', '2026-09-18 10:01:00'),
    (9002, 9001, 1, 'EVENT_UPDATED', '{"eventId":2}', 500, 'boom', false, 2,
     '2026-09-18 10:30:00', '2026-09-18 10:02:00.250', '2026-09-18 10:02:00.250')
ON CONFLICT (id) DO NOTHING;
