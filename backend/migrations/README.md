# Migrations

Empty on purpose, for now, and this file records why so the gap is visible rather than
mysterious.

Nothing in this project has ever written a migration. The Java backend and the Java event
processor both ran Hibernate with `ddl-auto: update`, so each created and altered the tables it
mapped, and the schema is whatever those two services happened to agree on.

This service does not do that. It reads `information_schema` at startup, compares it against
`internal/platform/postgres/expected-schema.txt`, and refuses to start when a column it needs is
missing. That is the right instinct for a schema two services share — but it means an empty
database is one this service cannot start against, and something else has to create the tables.

Today that something is `tests/e2e/fixtures/schema.sql`, a `pg_dump --schema-only` taken from a
database the Java backend had just built for itself. It works for tests and is not a deployment
story.

**What is needed here:** a migration tool and a first migration holding that same schema, so a
fresh deployment can create its own database. This becomes urgent when the event processor is
folded into this service, because at that point nothing else in the system writes DDL at all.
