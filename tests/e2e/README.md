# Integration tests

These tests start every component of the system in Docker, seed it with data, and then
check three things: that the web pages work in a real browser, that the backend and the
event processor send webhook payloads the provisioning receiver accepts, and that booking a
machine produces the correct Kubernetes object for Metal³.

```bash
./tests/e2e/run.sh                  # against the Go backend
./tests/e2e/run.sh --backend java   # against the published Java image
./tests/e2e/run.sh --keep           # do not shut down at the end
./tests/e2e/run.sh --only contract  # step 5 only
./tests/e2e/run.sh --only tests     # step 6 only
```

`run.sh` is the only thing you need to call. It starts the containers, seeds, runs the
checks, and shuts down.

Requirements: Docker, Node 22, and `npm install` inside `tests/e2e/` once.

---

## 1. Why no physical servers are needed

The reservation system books physical servers, so the obvious question is how you test it
without occupying them. The answer is that none of the code in this repository talks to a
server. Here is the full path from a user clicking "book" to a machine being installed:

```
1. Browser              POST /api/events
2. Backend              writes a row in the events table
3. Backend              polls the events table every 60 seconds
   (or event processor,  finds bookings starting in the next 5 minutes
   under --backend java)
4. Same service         POST to the URL in webhook_configs.url,
                        signed with X-Webhook-Signature
5. Provisioning         validates the payload, then calls the Kubernetes API:
   receiver             PATCH baremetalhost/<resourceName>
                        setting spec.image, spec.online, spec.userData
─────────────────────── everything above is code in your repositories ───────────────
6. Metal³ operator      sees the changed BareMetalHost, talks to the machine's BMC
7. Ironic               powers the machine on and writes the disk image
```

Steps 1 to 5 are yours. Step 6 onwards is the Metal³ project's software, which you did not
write and do not need to test.

So the test stack runs steps 1 to 5 for real, and simply does not run the Metal³ operator.
The Kubernetes cluster has the `BareMetalHost` resource definition installed, so the receiver
can create and patch those objects and the Kubernetes API validates them — but with no
operator watching, nothing acts on them. The object stays in the cluster, and the test reads
it back and checks its contents.

That is the whole trick. The test asserts on the instruction that would have been given to
the hardware, instead of on the hardware.

---

## 2. The containers

`compose.yaml` defines these. Project name is `prognose-integration`.

| Container | Image | What it is |
|---|---|---|
| `postgres` | `postgres:15-alpine` | The database, started empty. Under `--backend go` the backend applies `backend/migrations`; under `--backend java` Hibernate builds its own tables. |
| `keycloak` | `keycloak:24.0.1` | Authentication. Imports `keycloak/import/realm.generated.json`. |
| `kubernetes` | `rancher/k3s` | A Kubernetes control plane, started with `--disable-agent`. No nodes, no workloads — it only stores objects. |
| `kubernetes-setup` | `rancher/k3s` | Runs once and exits. Installs the `BareMetalHost` definition and creates the machine objects, then writes a kubeconfig the other containers use. |
| `provisioning-receiver` | built from GitHub | The real receiver from `netgroup-polito/polito-server-provisioning-webhook`. Verifies the signature, validates the payload, patches `BareMetalHost` objects. |
| `reference-receiver` | built from `examples/webhook-receiver/` | A second receiver that stores every payload it accepts so the contract check can read them. |
| `backend-go` *or* `backend-java` | built / published image | Selected by `--backend`. Both are reachable inside the network as `backend`. The Go one also announces due bookings, which is why the separate event processor only runs alongside the Java one. |
| `event-processor` | published image, **java profile only** | The Java service that polls for due bookings and sends the provisioning webhooks. Under the `go` profile the backend does this itself, so running both would announce everything twice. |
| `frontend` | built from `frontend/` | The production build behind nginx, not the dev server. |

Ports on your machine are deliberately unusual so this can run at the same time as the stack
in the repository root and the parity stack:

| | |
|---|---|
| frontend | http://localhost:23000 |
| backend | http://localhost:28080/api |
| Keycloak | http://localhost:28180 |
| Postgres | localhost:25432 (`prognose_user` / `integration`) |
| provisioning receiver | http://localhost:25001 |
| reference receiver | http://localhost:25002 |

---

## 3. What `run.sh` does, in order

1. **Builds `keycloak/import/realm.generated.json`** by running `keycloak/build-realm.mjs`.
   This reads the parity realm at `tests/fixtures/keycloak/realm.json` and adds
   `http://localhost:23000` to the allowed redirect addresses of the `resource-management-app`
   client. Without that, Keycloak refuses to send the browser back after login.

2. **Builds `kubernetes/hosts.generated.yaml`** by running `kubernetes/generate-hosts.mjs`.
   See section 5 for why this is generated rather than written by hand.

3. **`docker compose down -v`** then **`up -d --build --wait`**. The `--wait` makes it block
   until every container reports healthy.

4. **Waits for `http://localhost:28080/api/actuator/health`.**

5. **Applies `fixtures/webhooks.sql`**, which inserts two rows into `webhook_configs`. This
   happens *before* seeding on purpose — see section 6.

6. **Runs `seed.mjs`**, which creates 12 servers, 9 attached GPUs, a switch with 24 ports,
   2 storage resources, a second site, 4 operating system images and about 25 bookings, all
   through the REST API as `admin`.

7. **Runs `contract/check.mjs`** — section 7.

8. **Runs `npx playwright test`** — section 8.

9. **`docker compose down -v`**, unless you passed `--keep`.

Steps 7 and 8 both run even if the first one fails, so one run tells you about both.

---

## 4. How a booking becomes a Kubernetes object

Walking through it concretely, because this is the part that is hard to picture.

**The webhook rows.** `fixtures/webhooks.sql` inserts two rows in `webhook_configs`:

```
id 9001  url http://provisioning-receiver:5001/webhook   secret integration-secret
id 9002  url http://reference-receiver:8000/webhook      secret integration-secret
```

Both have `site_id` set to polito and `resource_id`/`resource_type_id` null, which is the
branch of `findRelevantWebhooksForResourceEvent` that matches every resource in the site.
Both receivers are started with `WEBHOOK_SECRET=integration-secret`, so the signatures match.

Note what this means: **pointing the system at a test receiver is a database row, not a code
change.** There is no configuration file involved.

**The trigger.** `EventProcessorService.processStartingEvents` runs on a timer and looks for
bookings that start within the next 5 minutes and have not been notified yet. The container
sets `EVENT_PROCESSOR_RATE=1000`, so it checks every second rather than every minute. A test
creates a booking that starts 60 seconds from now, and the webhook fires within a second or
two.

**The payload.** Flat JSON with `eventId`, `resourceName`, `imageUrl`, `checksumUrl`,
`sshKeys` and about fifteen other fields. Signed as
`base64(HMAC-SHA256(body, secret))` in the `X-Webhook-Signature` header.

**The receiver.** Verifies the signature, validates the body against a pydantic model, then
calls the Kubernetes API:

```
PATCH baremetalhost/srv-gpu-02 in namespace metal3
  spec.image.url         from imageUrl
  spec.image.checksum    from checksumUrl
  spec.image.checksumType  hardcoded to "sha256"  (this is a bug — see section 9)
  spec.image.format      guessed from the URL
  spec.online            true
  spec.userData          a reference to secret srv-gpu-02-userdata
```

It also creates that secret, containing a cloud-config file with the booking owner's SSH
keys.

**The assertion.** `support/cluster.mjs` reads the object back by running kubectl inside the
cluster container:

```js
docker compose exec -T kubernetes kubectl -n metal3 get baremetalhost srv-gpu-02 -o json
```

`machineEventually(name, predicate)` polls that every 500ms until the predicate is true or it
gives up, because every step above is asynchronous.

Then `journeys/5-a-booking-reaches-the-lab.spec.mjs` checks the image URL matches the one the
booking selected, that `spec.online` is true, and that the secret contains the SSH key.

---

## 5. Why some files are generated

**`kubernetes/hosts.generated.yaml`** — the `BareMetalHost` objects.

The receiver does not create these objects. It patches one that already exists, looked up by
the `resourceName` field of the payload, which is the resource name an administrator typed
into the admin UI. So a resource in Postgres and a machine in Kubernetes have to have the
same name, and nothing in the system checks that they do.

`generate-hosts.mjs` imports the server list from `seed.mjs` and produces one `BareMetalHost`
per entry, using the same names. That removes the possibility of them disagreeing here. In
production it is a real risk: renaming a resource in the admin UI silently stops it being
provisioned, with no error anywhere. Written up in `backend-next-steps.md` §17.

`srv-old-12` is skipped because its specs declare no BMC address.

**`keycloak/import/realm.generated.json`** — the realm.

Derived from the parity realm rather than copied, because that file pins the user IDs and
group IDs that seeded resources and bookings refer to. A separate copy that drifted would
produce a stack where the data points at users who do not exist.

**Nothing loads a schema any more.** It used to: `fixtures/schema.sql` was a `pg_dump` taken
from a database Java had built, mounted into Postgres, because nothing could create the tables.
The backend now carries its own migrations in `backend/migrations` and applies them at startup,
so the stack exercises the path a real deployment takes.

Produced with `pg_dump --schema-only` against a database the Java backend had just started
against. Java's Hibernate creates its own tables on first run (`ddl-auto: update`). The Go
service does not: it reads `information_schema` and refuses to start if a column is missing.
So an empty database is one the Go service cannot start against, and the schema has to be
applied before either backend connects. Postgres runs it from
`/docker-entrypoint-initdb.d/`.

---

## 6. Why webhooks are enabled before seeding

`processStartingEvents` sets `start_notified_at` on a booking whether or not any webhook was
actually configured, and never looks at that booking again.

If the webhook rows were inserted after seeding, every booking created during seeding would
already be marked as notified, and no webhook would ever fire for them. The first version of
this script did it in that order and recorded zero deliveries.

---

## 7. The contract check

`contract/check.mjs` reads every payload the reference receiver stored, groups them by sender
and event type, and compares each against `contract/provisioning-receiver.schema.json`.

That schema file is a transcription of `app/models.py` in the receiver's repository. It is a
copy, so it can go stale; the file says so at the top and explains how to refresh it.

The check reports three things:

- **fields required by the receiver that the sender did not send** — the payload would be
  rejected with HTTP 422;
- **fields the sender sent that the receiver does not declare** — pydantic discards them
  silently;
- **fields the receiver declares that nobody ever sends.**

It reads payloads that were really transmitted rather than constructing them from the Java
DTO classes, because the classes do not match what is sent. `BatchEventWebhookPayload` in the
event processor is declared but never constructed, and carries a field name that was renamed.

Current output against the Java backend:

```
74 deliveries recorded, 3 distinct kinds

REFUSED   backend EVENT_CREATED
            missing required: eventId, eventStart, eventEnd, resourceId, resourceName, resourceType
            sent but not accepted, so silently dropped: data
REFUSED   backend RESOURCE_CREATED
            missing required: eventId, eventStart, eventEnd, resourceId, resourceName, resourceType
            sent but not accepted, so silently dropped: data
accepted  event-processor EVENT_START
            sent but not accepted, so silently dropped: operatingSystem, checksumType

accepted but never sent by anybody: imageFormat
```

Reading that: the backend's own webhook deliveries have never worked with this receiver. Its
payload nests everything under `data`, so six required fields are missing from the top level.
Only the event processor's payloads are accepted, and those are the ones that provision
machines.

---

## 8. The tests

### What Playwright is doing here

Playwright is two things at once in this suite, which is worth separating.

**It drives a real Chromium browser.** It starts the browser, navigates to
http://localhost:23000, types into the Keycloak login form, clicks buttons, and reads the
rendered page. The assertions look at what a person would see — whether the text
`srv-gpu-01` appears on the page — not at HTTP responses. This is the only way to catch a
frontend that renders nothing because a field was renamed, since the frontend does not throw
when data is missing.

It also saves the logged-in browser session to a file after the first login, so the later
tests reuse it instead of going through Keycloak again. That is the `signed in` group.

**It is also being used as a plain test runner**, with no browser at all, for the two
`system` tests. Those call the REST API with `fetch` and run `kubectl` through
`docker compose exec`. There is no browser involved; Playwright is providing the test
structure, the assertions, the retries and the reporting. It could have been a different
tool, but using one runner means one command and one report.

When a test fails, Playwright writes a screenshot, a video and a trace into `.playwright/`.
Open a trace with:

```bash
cd tests/e2e && npx playwright show-trace .playwright/<test-directory>/trace.zip
```

### The three groups

`playwright.config.mjs` defines them.

**`signed in`** — `journeys/signin.setup.mjs`. Logs in as each of the three users through the
real Keycloak login form and saves the browser session to `.playwright/sessions/<user>.json`.
The other browser tests load those files instead of logging in again.

**`journeys`** — files `1-` to `3-`. Real browser, using a saved session.

| File | Checks |
|---|---|
| `1-the-lab-is-visible` | The resource explorer shows `srv-gpu-01` and `srv-cpu-04`, shows `rm-srv-01` from the other site, shows `srv-old-12` as in maintenance, and that no API call returned 4xx or 5xx. |
| `2-my-bookings-are-mine` | jsmith's bookings page shows their own current booking and not gverdi's booking on the same machine. |
| `3-roles-are-separate` | jsmith is not offered Administration or Dashboard in the navigation; gverdi is, and it lists the site's machines. |

**`system`** — files `4-` and `5-`. No browser and no login. These are in a separate group on
purpose: when the backend will not talk to a browser, every test in the other two groups
fails at once, and these still run and still explain why.

| File | Checks |
|---|---|
| `4-the-browser-is-allowed-to-ask` | `OPTIONS /api/resources` is answered without a token and with the right CORS headers. |
| `5-a-booking-reaches-the-lab` | A booking patches the `BareMetalHost` with the right image and the owner's SSH key; and that the checksum algorithm is preserved. |

Every browser assertion names a specific string the seed created — `srv-gpu-01`,
`Distributed training run` — rather than counting rows. The frontend has no TypeScript and no
schema validation, and 23 places where it does `Array.isArray(x) ? x : []`. If a response
changes shape, the page renders an empty list with no error. A test that counted rows would
pass. A test that looks for `srv-gpu-01` fails.

---

## 9. Current results

From a clean `--backend java` run: **11 passed, 1 failed.**

**The failure is a genuine bug**, in the provisioning receiver rather than in this
repository. `journeys/5-…` › *Metal3 is asked to work out the checksum algorithm itself*. In
the receiver's `app/utils.py`:

```python
checksum_type="sha256", # Assumiamo sha256 per i link diretti
```

The algorithm is hardcoded, so the `checksumType` the payload carries is discarded. The
`debian-12` image is published with `SHA512SUMS`, so the `BareMetalHost` names a list of
SHA-512 digests and declares them SHA-256, and Ironic rejects the image. Nothing reports it:
the webhook returned 200 and the booking is marked notified, and the rejection happens inside
Ironic minutes later.

The test expects `auto`, which is the value Metal³'s own schema recommends — it detects the
algorithm from the digest, so nothing has to carry it correctly. Written up in
`provisioning-webhook-next-steps.md` section 1, with the related frontend cleanup in
`backend-next-steps.md` §15.

`--backend go` gives the same result: 11 passed, 1 failed, the same failure.

Until 2026-09-21 it did not. The Go backend answered the CORS preflight request with 401,
which made all six browser tests fail at once:

```
OPTIONS /api/resources   Origin: http://localhost:23000
  java → 200  Access-Control-Allow-Origin: http://localhost:23000
  go   → 401  empty
```

Before any cross-origin request carrying an `Authorization` header, a browser first sends an
`OPTIONS` request with no credentials. The Go backend required authentication on it and
refused, so the browser never made the real request and every page showed "Failed to fetch".

This is worth knowing about in relation to the parity suite, which compares both backends
across all 68 operations byte for byte and reported them identical the whole time. It cannot
detect this: `OPTIONS` is not an operation in the OpenAPI document, and parity sends its
requests server-to-server with a token already attached. Preflight only happens in a browser.
Fixed in `backend/internal/platform/web/crossorigin.go`.

---

## 10. Reproducing a failed run

Every timestamp the seed produces is derived from one instant, printed at the end of seeding:

```
repeat this exact run with SEED_NOW=2026-09-20T23:18:50.653Z
```

Pass that back as an environment variable to get the same data again. The default is the
current time, because bookings have to be near the present for the calendar and the event
processor to behave normally.

---

## 11. Files

```
run.sh                         the entry point
compose.yaml                   the containers
seed.mjs                       creates the test data through the REST API
package.json                   Playwright
playwright.config.mjs          the three test groups

fixtures/webhooks.sql          the two webhook_configs rows

keycloak/build-realm.mjs       adds this stack's redirect address to the parity realm

kubernetes/baremetalhosts-crd.yaml   vendored from metal3-io/baremetal-operator v0.8.0
kubernetes/generate-hosts.mjs        builds the machine objects from seed.mjs's server list
kubernetes/setup.sh                  installs the definition and the machines into k3s

contract/provisioning-receiver.schema.json   what the receiver accepts
contract/check.mjs                           compares sent payloads against it

support/api.mjs                signs in and calls the REST API
support/cluster.mjs            reads BareMetalHost objects out of the cluster
support/pages.mjs              opening the navigation drawer, watching for failed calls

journeys/                      the tests
```

---

## 12. Users

All passwords are `password`.

| | | |
|---|---|---|
| `admin` | global admin | resources, images, booking on behalf of others |
| `gverdi` | site admin of `polito` | site-scoped administration |
| `jsmith` | ordinary user | booking machines, My Bookings |

---

## 13. Not done yet

- A test that creates a booking through the calendar form. At the moment bookings in tests
  are created through the API. The form is the only place the frontend's request shape is
  exercised, and its conflict check treats an unreadable response as "busy", which would
  block every booking without showing an error.
- A response shape check in `apiCore.js` for development mode, and logging in those 23
  `Array.isArray` guards. Both are cheaper than browser tests and would catch renamed fields
  on every manual click-through.
- A test covering the switch and its 24 ports. `Cisco Nexus 9364C` is in the API response but
  was not found on the resource explorer page, and I did not work out how that page groups or
  limits what it renders.
- CI is written (`.github/workflows/integration.yml`) but cannot run until `backend`
  is committed to git. It is currently untracked.
