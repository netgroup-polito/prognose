# Migrations

The SQL that creates and changes this service's schema. Files are named
`<number>_<what it does>.sql` and applied in order of that number.

The service applies them when it starts, before it checks the schema against
`internal/platform/postgres/expected-schema.txt`. Set `RUN_MIGRATIONS=false` where they are
applied out of band instead.

## Adding one

Write the next number. Never edit a file that has been applied anywhere: the databases that
already ran it will never see the change, so what you meant as a correction becomes a
difference between deployments that nothing will tell you about. Correct it with a new
migration.

Nothing here may drop a table or a column, or rewrite rows, unless that is the explicit and
reviewed point of the migration. The runner will not stop you.

## Why 0001 looks like a database dump

Because it is one. Until this existed, nothing in the project had ever written a
`CREATE TABLE`. Both Java services ran Hibernate with `ddl-auto: update`, so each created and
altered the tables its entity classes described, and the schema in production was the
accumulated result of every version ever deployed.

`0001_initial.sql` is `pg_dump --schema-only` taken from a database the Java backend had just
built for itself. It is deliberately not tidied. Existing databases have to match whatever is
written here, and improving the shape now would put every running deployment out of step with
it on day one.

## Running it against a database that already has the schema

Most of them do, and the runner is built around that. It works out which of three states it is
in before applying anything:

| | |
|---|---|
| No expected tables, nothing recorded | A fresh database. Everything is applied. |
| All expected tables, nothing recorded | A database the Java services built. The first migration is recorded as applied **without being run** — the step usually called baselining — and anything after it is applied normally. |
| Some expected tables, nothing recorded | Neither. Nothing is applied and the error names the tables that are missing, because no rule that guesses here is safe. |

A Postgres advisory lock is held for the whole run, so two replicas starting together cannot
both apply the same file. Each migration runs in its own transaction.

## The database user needs to be allowed to create tables

Obvious once said, and easy to miss when the database is not the chart's own. Where
`postgresql.enabled` is true the chart creates the database and the service owns it, so this
is already true. Against an external database, whoever `DB_USER` is must be able to run
`CREATE TABLE`, at least on the first start.

If your operations people would rather the service never held that right, set
`RUN_MIGRATIONS=false` and apply `0001_initial.sql` yourself. The service will then check the
schema at startup as it always does and refuse to start if it is not there, which is the
failure you want rather than a silent one.

## Checking a change

`internal/platform/postgres/migrate_test.go` covers ordering, duplicate numbers and naming,
and checks that the first migration creates every table the service reads and destroys
nothing.

`migrate_database_test.go` covers the three states above against a real Postgres, including
that a database with rows in it still has them afterwards. It is skipped unless you give it
one:

```bash
docker run --rm -d -p 55432:5432 -e POSTGRES_PASSWORD=test --name migrate-test postgres:15-alpine
TEST_DATABASE_URL=postgres://postgres:test@localhost:55432/postgres \
  go test ./internal/platform/postgres/ -run Database -v
docker rm -f migrate-test
```
