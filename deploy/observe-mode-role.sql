-- A database role for a second deployment that reads another deployment's database, with
-- the backend in observe mode (EVENT_PROCESSOR_MODE=observe, PROVISIONERS_FILE set,
-- RUN_MIGRATIONS=false).
--
-- The grants make the writes that would disturb the owning deployment impossible rather than
-- merely unlikely:
--
--   - no CREATE on the schema and ownership of nothing, so no migration or other DDL runs;
--   - events: no UPDATE of start_notified_at or end_notified_at, and no DELETE, so it cannot
--     mark a booking announced or remove a cancelled one, which is the owning deployment's
--     announcer's work. Deleting a resource or a site removes bookings too, so those are
--     refused and roll back as well;
--   - webhook_configs and webhook_logs: read only. With PROVISIONERS_FILE the backend never
--     writes them, and a webhook left with no resource and no resource type would receive
--     every booking the owning deployment announces;
--   - everything else as the API needs it, so bookings, resources, images, notifications and
--     SSH keys can be used as usual.
--
-- Run it as a superuser of the owning database, which ALTER ROLE ... SET log_statement needs:
--
--   psql -v role=prognose_preprod -v password="$PASSWORD" -d prognosedb -f observe-mode-role.sql
--
-- It adds a role and grants; it changes no table and no row.

CREATE ROLE :"role" LOGIN PASSWORD :'password' CONNECTION LIMIT 5;

-- A session left open inside a transaction holds its locks until this ends it.
ALTER ROLE :"role" SET idle_in_transaction_session_timeout = '30s';
-- Every statement that changes data, in the server's log.
ALTER ROLE :"role" SET log_statement = 'mod';

SELECT format('GRANT CONNECT ON DATABASE %I TO %I', current_database(), :'role') \gexec
GRANT USAGE ON SCHEMA public TO :"role";

GRANT SELECT, INSERT, UPDATE, DELETE ON ALL TABLES IN SCHEMA public TO :"role";
GRANT USAGE, SELECT ON ALL SEQUENCES IN SCHEMA public TO :"role";

REVOKE UPDATE, DELETE ON events FROM :"role";
GRANT UPDATE (created_at, updated_at, checksum_type, checksum_url, custom_parameters, deleted,
              description, end_time, image_url, keycloak_id, operating_system, start_time,
              title, resource_id)
   ON events TO :"role";

REVOKE INSERT, UPDATE, DELETE ON webhook_configs, webhook_logs FROM :"role";
