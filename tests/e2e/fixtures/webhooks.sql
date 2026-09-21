-- The two webhooks the suite runs with.
--
-- These are inserted rather than created through the API because the API generates a random
-- 32-byte secret and will not accept one, and the receivers have to be started with a secret
-- they already know. Creating webhooks through the API is covered thoroughly elsewhere — the
-- parity suite has 23 cases for it — so nothing is lost by writing the rows directly.
--
-- Both are site-wide: resource_id and resource_type_id are NULL and site_id is polito, which
-- is the branch of findRelevantWebhooksForResourceEvent that matches every resource in a
-- site. So every booking in polito reaches both receivers.
--
--   psql "$DATABASE_URL" -f integration-tests/fixtures/webhooks.sql

INSERT INTO webhook_configs
    (id, name, url, event_type, enabled, resource_id, resource_type_id, secret, site_id,
     include_sub_resources, max_retries, retry_delay_seconds, created_at, updated_at)
VALUES
    -- The receiver that runs in the lab. It validates the payload and patches a
    -- BareMetalHost, so a payload it does not accept comes back as 422.
    (9001, 'provisioning', 'http://provisioning-receiver:5001/webhook', 'ALL', true,
     NULL, NULL, 'integration-secret', '3b5d97ab-03fb-488c-b41e-11f9748c8434',
     true, 3, 60, now(), now()),

    -- The example receiver, which stores every payload both senders produce. contract/check.mjs
    -- reads them from here, so it compares what was really sent rather than what a DTO class
    -- says should have been sent.
    (9002, 'recorder', 'http://reference-receiver:8000/webhook', 'ALL', true,
     NULL, NULL, 'integration-secret', '3b5d97ab-03fb-488c-b41e-11f9748c8434',
     true, 3, 60, now(), now())
ON CONFLICT (id) DO NOTHING;
