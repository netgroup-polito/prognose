#!/usr/bin/env bash
# Brings both stacks up from nothing, so that a comparison starts from a state the two
# services agree on down to the last identifier.
#
# Run this before every `parity compare`. The suite is not idempotent and is not meant to
# be: it creates people, sites and bookings, and some of what it creates cannot be undone
# through the API — deleting a site leaves behind the realm role that administered it, and
# the rows a run writes carry identifiers that only that run knows how to pair. Starting
# from nothing is cheaper than making every case tidy up after itself, and it is honest: a
# run that begins from a known state is a run whose result means something.
#
#   ./parity/seed-both.sh
#   go run ./cmd/parity compare -java http://localhost:18080/api -go http://localhost:18081/api \
#       -keycloak http://localhost:18180 -go-keycloak http://localhost:18181 \
#       -logins admin:password,gverdi:password,jsmith:password \
#       -java-db postgres://prognose_user:parity@localhost:15433/prognosedb \
#       -go-db   postgres://prognose_user:parity@localhost:15434/prognosedb
#
# Neither Keycloak is seeded. Everything the database refers to — the two sites and the
# three people, with the identifiers stored in resources, bookings and SSH keys — comes
# from parity/keycloak/realm.json, which pins those identifiers so that a database copied
# from one side still makes sense on the other.
set -euo pipefail

here="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
compose=(docker compose -f "$here/compose.yaml")

# answers reports whether an address is serving yet, with whichever client is installed.
answers() {
    if command -v curl > /dev/null; then
        curl -sf "$1" > /dev/null 2>&1
    elif command -v wget > /dev/null; then
        wget -q -O- "$1" > /dev/null 2>&1
    else
        python3 -c "import sys,urllib.request; urllib.request.urlopen(sys.argv[1])" "$1" > /dev/null 2>&1
    fi
}

# waitFor gives an address a few minutes to start answering.
waitFor() {
    local address="$1" name="$2"
    for _ in $(seq 1 90); do
        if answers "$address"; then
            echo "  $name is up"
            return 0
        fi
        sleep 4
    done

    echo "$name never answered at $address" >&2
    return 1
}

echo "tearing down whatever is left of the last run…"
"${compose[@]}" down -v > /dev/null 2>&1 || true

echo "starting both Keycloaks, both databases and the receiver…"
"${compose[@]}" up -d keycloak-java keycloak-go postgres-java postgres-go webhook-receiver

waitFor http://localhost:18180/realms/resource-management "the Java Keycloak"
waitFor http://localhost:18181/realms/resource-management "the Go Keycloak"

echo "starting the Java service…"
"${compose[@]}" up -d backend-java
waitFor http://localhost:18080/api/actuator/health "the Java service"

echo "seeding through the API…"
KEYCLOAK_URL=http://localhost:18180 \
    API_URL=http://localhost:18080/api \
    ADMIN_PASSWORD=password \
    node "$here/../../tests/fixtures/seed.mjs"

echo "applying the rows the API cannot create…"
for fixture in "$here"/fixtures/*.sql; do
    "${compose[@]}" exec -T postgres-java psql -U prognose_user -d prognosedb -q < "$fixture"
done

# Both databases are restored from the same dump, the Java one included. Restoring only
# the Go side would leave the two with the same rows in a different physical order, and
# several queries have no ORDER BY — the Java ones do not either — so the two services
# would list the same bookings in a different sequence for no reason anybody could act on.
echo "copying the seeded database to both sides, so their row order matches…"
"${compose[@]}" exec -T postgres-java pg_dump -U prognose_user -d prognosedb --clean --if-exists \
    > "$here/seeded.sql"
for database in postgres-java postgres-go; do
    "${compose[@]}" exec -T "$database" psql -U prognose_user -d prognosedb -q < "$here/seeded.sql" > /dev/null
done
rm -f "$here/seeded.sql"

echo "starting the Go service, and restarting the Java one on the restored database…"
"${compose[@]}" up -d --build backend-go
"${compose[@]}" restart backend-java

waitFor http://localhost:18080/api/actuator/health "the Java service"
waitFor http://localhost:18081/api/actuator/health "the Go service"

echo
echo "both stacks are ready"
