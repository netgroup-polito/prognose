-- The two webhooks the suite runs with.
--
-- These are inserted rather than created through the API because the API generates a random
-- 32-byte secret and will not accept one, and the receivers have to be started with a secret
-- they already know. Creating webhooks through the API is covered by the backend's own
-- tests, so nothing is lost by writing the rows directly.
--
-- Both have site_id polito and no resource or resource type, which matches every resource,
-- so every booking reaches both receivers.
--
--   psql "$DATABASE_URL" -f tests/e2e/fixtures/webhooks.sql

INSERT INTO webhook_configs
    (id, name, url, event_type, enabled, resource_id, resource_type_id, secret, site_id,
     include_sub_resources, max_retries, retry_delay_seconds, created_at, updated_at)
VALUES
    -- The receiver that runs in the lab. It validates the payload and patches a
    -- BareMetalHost, so a payload it does not accept comes back as 422.
    (9001, 'provisioning', 'http://metal3-provisioner:5001/webhook', 'ALL', true,
     NULL, NULL, 'integration-secret', '3b5d97ab-03fb-488c-b41e-11f9748c8434',
     true, 3, 60, now(), now()),

    -- The example receiver, which stores every payload both senders produce. contracts/check.mjs
    -- reads them from here, so it compares what was really sent rather than what a DTO class
    -- says should have been sent.
    (9002, 'recorder', 'http://reference-receiver:8000/webhook', 'ALL', true,
     NULL, NULL, 'integration-secret', '3b5d97ab-03fb-488c-b41e-11f9748c8434',
     true, 3, 60, now(), now())
ON CONFLICT (id) DO NOTHING;
