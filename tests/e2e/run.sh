#!/usr/bin/env bash
#
# Starts the whole system in Docker, fills it with test data, and runs the checks.
#
# The procedure is six steps, at the bottom of this file under "THE PROCEDURE". Everything
# above that point is option parsing and helper functions.
#
#   1. Generate the Keycloak realm and the list of machines
#   2. Start the containers
#   3. Enable the two webhooks
#   4. Create resources, images and bookings through the REST API
#   5. Compare sent webhook payloads against what the receiver accepts
#   6. Run the Playwright tests
#
# README.md explains what each step is for. Section 3 follows this same numbering.
#
#   ./tests/e2e/run.sh                  # against the Go backend
#   ./tests/e2e/run.sh --backend java   # against the published Java image
#   ./tests/e2e/run.sh --keep           # do not shut the containers down at the end
#   ./tests/e2e/run.sh --only contract  # step 5 only
#   ./tests/e2e/run.sh --only tests     # step 6 only

set -euo pipefail

here="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"

# ---------------------------------------------------------------------------------------
# OPTIONS
# ---------------------------------------------------------------------------------------

backend=go
keep=no
only=all

while [ $# -gt 0 ]; do
    case "$1" in
        --backend) backend="$2"; shift 2 ;;
        --keep)    keep=yes; shift ;;
        --only)    only="$2"; shift 2 ;;
        *) echo "unknown option: $1" >&2; exit 2 ;;
    esac
done

case "$backend" in
    go|java) ;;
    *) echo "--backend must be go or java, not $backend" >&2; exit 2 ;;
esac

case "$only" in
    all|contract|tests) ;;
    *) echo "--only must be contract or tests, not $only" >&2; exit 2 ;;
esac

FRONTEND_URL=http://localhost:23000
BACKEND_URL=http://localhost:28080/api
KEYCLOAK_URL=http://localhost:28180
RECORDER_URL=http://localhost:25002

# ---------------------------------------------------------------------------------------
# HELPERS
# ---------------------------------------------------------------------------------------

# Only one backend container starts, chosen by profile. Both publish port 28080.
compose=(docker compose -f "$here/compose.yaml" --profile "$backend")

# Shutting down names both profiles. A stack left running under the other one is invisible
# to `down --profile go`, and then the next start fails with a port allocation error that
# does not mention the real cause.
bothProfiles=(docker compose -f "$here/compose.yaml" --profile go --profile java)

step() { printf '\n\033[1m%s\033[0m\n' "$*"; }
detail() { printf '   %s\n' "$*"; }

# waitForHttp polls a URL until it answers, for up to six minutes.
waitForHttp() {
    local url="$1" name="$2"
    for _ in $(seq 1 90); do
        if curl -sf "$url" > /dev/null 2>&1; then
            detail "$name is answering"
            return 0
        fi
        sleep 4
    done
    echo "$name never answered at $url" >&2
    "${compose[@]}" logs --tail 50 >&2
    return 1
}

runSql() { "${compose[@]}" exec -T postgres psql -U prognose_user -d prognosedb -q; }

shutDown() {
    local status=$?
    # Here rather than in whatever called this: once the stack is down there is nothing left
    # to read the logs of.
    if [ "$status" -ne 0 ]; then
        step "What the services said"
        "${compose[@]}" logs --tail 200 || true
    fi
    if [ "$keep" = yes ]; then
        step "Left running. Shut it down with:"
        detail "docker compose -f tests/e2e/compose.yaml --profile go --profile java down -v"
        detail "frontend $FRONTEND_URL   backend $BACKEND_URL   keycloak $KEYCLOAK_URL"
    else
        "${bothProfiles[@]}" down -v > /dev/null 2>&1 || true
    fi
}
trap shutDown EXIT

# ---------------------------------------------------------------------------------------
# THE PROCEDURE
# ---------------------------------------------------------------------------------------

step "1/6  Generating the Keycloak realm and the list of machines"

# Keycloak refuses to redirect a browser anywhere it has not been told about, and the realm
# this is derived from only knows http://localhost:3000.
node "$here/keycloak/build-realm.mjs"

# One BareMetalHost per server in seed.mjs, using the same names. The Metal3 provisioner
# looks a machine up by the resource name in the booking, so the two have to match.
node "$here/kubernetes/generate-hosts.mjs" > "$here/kubernetes/hosts.generated.yaml"
detail "$(grep -c 'kind: BareMetalHost' "$here/kubernetes/hosts.generated.yaml") machines will exist in Kubernetes"

step "2/6  Starting the containers, with the $backend backend"

"${bothProfiles[@]}" down -v > /dev/null 2>&1 || true
"${compose[@]}" up -d --build --wait --wait-timeout 600
waitForHttp "$BACKEND_URL/actuator/health" "the $backend backend"

step "3/6  Enabling the two webhooks"

# This has to happen before step 4, not after. The event processor sets start_notified_at on
# a booking whether or not any webhook was configured, and never looks at that booking again.
# Enabling webhooks after seeding would leave every seeded booking already marked as
# notified, and nothing would ever be sent.
runSql < "$here/fixtures/webhooks.sql"
detail "9001 -> metal3-provisioner   9002 -> reference-receiver (records payloads)"

step "4/6  Creating resources, images and bookings through the REST API"

KEYCLOAK_URL="$KEYCLOAK_URL" \
    API_URL="$BACKEND_URL" \
    ADMIN_PASSWORD=password \
    node "$here/../fixtures/seed.mjs"

# Steps 5 and 6 both run even when the first of them fails, because they look at unrelated
# things: a rejected webhook payload says nothing about whether the pages render.
failures=()

step "5/6  Comparing the webhook payloads that were sent against what the receiver accepts"

if [ "$only" = all ] || [ "$only" = contract ]; then
    node "$here/../../contracts/check.mjs" || failures+=("the webhook contract")
else
    detail "skipped by --only $only"
fi

step "6/6  Running the Playwright E2E tests"

if [ "$only" = all ] || [ "$only" = tests ]; then
    detail "signed in  — logs in as admin, gverdi and jsmith, saves the browser sessions"
    detail "journeys   — three tests in a real browser, using those sessions"
    detail "system     — two tests with no browser: CORS, and booking a machine"

    # Forget the payloads seeding produced, so a test asserting on what it caused is not
    # reading something from twenty minutes ago.
    curl -sf -X DELETE "$RECORDER_URL/deliveries" > /dev/null

    (cd "$here" && npx playwright test) || failures+=("the Playwright tests")
else
    detail "skipped by --only $only"
fi

if [ ${#failures[@]} -gt 0 ]; then
    step "FAILED: ${failures[*]}"
    exit 1
fi

step "All checks passed"
