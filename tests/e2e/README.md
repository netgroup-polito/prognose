# End-to-end tests

These start every component of the system in Docker, seed it with data, and then check three
things: that the web pages work in a real browser, that the payloads sent to provisioners are
ones a provisioner accepts, and that booking a machine produces the right Kubernetes object
for Metal³.

```bash
./tests/e2e/run.sh                  # against the Go backend
./tests/e2e/run.sh --backend java   # against the published Java image
./tests/e2e/run.sh --keep           # do not shut down at the end
./tests/e2e/run.sh --only contract  # the payload check only
./tests/e2e/run.sh --only tests     # the Playwright tests only
```

`run.sh` is the only thing you need to call. It starts the containers, seeds, runs the
checks, prints the services' logs if anything failed, and shuts down.

Requirements: Docker, Node 22, and `npm install` inside `tests/e2e/` once.

---

## 1. Why no physical servers are needed

The system books physical servers, so the obvious question is how to test it without
occupying them. The answer is that nothing in this repository talks to a server. Here is the
full path from a user clicking "book" to a machine being installed:

```
1. Browser              POST /api/events
2. Backend              writes a row in the events table
3. Backend              looks every minute for bookings starting in the next 5 minutes
   (or the Java event
   processor, under
   --backend java)
4. Same service         POST to each matching webhook's URL,
                        signed with X-Webhook-Signature
5. Metal3 provisioner   validates the payload, then calls the Kubernetes API:
   (provisioners/metal3) PATCH baremetalhost/<resourceName>
                        setting spec.image, spec.online, spec.userData
─────────────────────── everything above is in this repository ──────────────────────
6. Metal³ operator      sees the changed BareMetalHost, talks to the machine's BMC
7. Ironic               powers the machine on and writes the disk image
```

Steps 6 and 7 are the Metal³ project's software, which this project does not need to test.

So the test stack runs steps 1 to 5 for real, and does not run the Metal³ operator. The
Kubernetes cluster has the `BareMetalHost` resource definition installed, so the provisioner
can patch those objects and the Kubernetes API validates them, but with no operator watching,
nothing acts on them. The test reads the object back and checks its contents: it asserts on
the instruction that would have been given to the hardware, instead of on the hardware.

---

## 2. The containers

`compose.yaml` defines these. The project name is `prognose-integration`.

| Container | Image | What it is |
|---|---|---|
| `postgres` | `postgres:15-alpine` | The database, started empty. Under `--backend go` the backend applies `backend/migrations`; under `--backend java` Hibernate builds its own tables. |
| `keycloak` | `keycloak:24.0.1` | Authentication. Imports `keycloak/import/realm.generated.json`. |
| `kubernetes` | `rancher/k3s` | A Kubernetes control plane, started with `--disable-agent`. No nodes and no workloads: it only stores objects. |
| `kubernetes-setup` | `rancher/k3s` | Runs once and exits. Installs the `BareMetalHost` definition, creates the machine objects, and writes a kubeconfig the other containers use. |
| `metal3-provisioner` | built from `provisioners/metal3/` | The Metal3 provisioner the lab runs. Verifies the signature, validates the payload, patches `BareMetalHost` objects. |
| `reference-receiver` | built from `provisioners/example/` | A second receiver that stores every payload it accepts, so the contract check can read them. |
| `backend-go` *or* `backend-java` | built / published image | Selected by `--backend`. Both are reachable inside the network as `backend`. The Go one also announces due bookings, which is why the separate event processor only runs alongside the Java one. |
| `event-processor` | published image, **java profile only** | The Java service that looks for due bookings and sends the provisioning deliveries. Under the `go` profile the backend does this itself, and running both would announce everything twice. |
| `frontend` | built from `frontend/` | The production build behind nginx, not the dev server. |

The ports on your machine are unusual on purpose, so this can run at the same time as the
local stack in `deploy/compose`:

| | |
|---|---|
| frontend | http://localhost:23000 |
| backend | http://localhost:28080/api |
| Keycloak | http://localhost:28180 |
| Postgres | localhost:25432 (`prognose_user` / `integration`) |
| Metal3 provisioner | http://localhost:25001 |
| reference receiver | http://localhost:25002 |

---

## 3. What `run.sh` does, in order

1. **Generates the Keycloak realm and the machine list.** `keycloak/build-realm.mjs` reads
   the fixture realm at `tests/fixtures/keycloak/realm.json` and adds
   `http://localhost:23000` to the redirect addresses of the `resource-management-app`
   client; without that, Keycloak refuses to send the browser back after login.
   `kubernetes/generate-hosts.mjs` writes `kubernetes/hosts.generated.yaml` (section 5).
2. **Starts the containers**: `docker compose down -v`, then `up -d --build --wait`, which
   blocks until every container reports healthy, then waits for the backend's health check.
3. **Enables the two webhooks** by applying `fixtures/webhooks.sql`, before seeding on
   purpose (section 6).
4. **Seeds**, with `tests/fixtures/seed.mjs`: 12 servers, 9 attached GPUs, a switch with 24
   ports, 2 storage resources, a second site, 4 operating system images and about 25
   bookings, all through the REST API as `admin`.
5. **Compares the payloads that were sent** against the contract, with `contracts/check.mjs`
   (section 7).
6. **Runs the Playwright tests** (section 8).

Steps 5 and 6 both run even if the first one fails, so one run reports on both. At the end the
stack is shut down, unless you passed `--keep`.

---

## 4. How a booking becomes a Kubernetes object

**The webhook rows.** `fixtures/webhooks.sql` inserts two rows in `webhook_configs`:

```
id 9001  url http://metal3-provisioner:5001/webhook   secret integration-secret
id 9002  url http://reference-receiver:8000/webhook      secret integration-secret
```

Both have `site_id` set to polito and no resource or resource type, so they match every
resource. Both receivers are started with `WEBHOOK_SECRET=integration-secret`, so the
signatures match. Pointing the system at a test receiver is a database row, not a code
change.

**The trigger.** The announcer looks for bookings that start within the next 5 minutes and
have not been announced yet. The stack sets `EVENT_PROCESSOR_RATE=1000`, so it looks every
second rather than every minute. A test creates a booking that starts 60 seconds from now,
and the delivery goes out within a second or two.

**The payload.** Flat JSON with `eventId`, `resourceName`, `imageUrl`, `checksumUrl`,
`sshKeys` and about fifteen other members, signed as `base64(HMAC-SHA256(body, secret))` in
the `X-Webhook-Signature` header.

**The provisioner.** Verifies the signature, validates the body, then calls the Kubernetes
API:

```
PATCH baremetalhost/srv-gpu-02 in namespace metal3
  spec.image.url           from imageUrl
  spec.image.checksum      from checksumUrl
  spec.image.checksumType  auto: Metal3 works the algorithm out from the digest
  spec.image.format        inferred from the URL
  spec.online              true
  spec.userData            a reference to secret srv-gpu-02-userdata
```

It also writes that secret: a cloud-config with the booking owner's public keys.

**The assertion.** `support/cluster.mjs` reads the object back by running kubectl inside the
cluster container:

```
docker compose exec -T kubernetes kubectl -n metal3 get baremetalhost srv-gpu-02 -o json
```

`machineEventually(name, predicate)` polls that every 500 ms until the predicate holds or it
gives up, because every step above is asynchronous. Then
`journeys/5-a-booking-reaches-the-lab.spec.mjs` checks that the image is the one the booking
chose, that `spec.online` is true, that the secret holds the owner's key, and that the
checksum algorithm is left to Metal3.

---

## 5. Why some files are generated

**`kubernetes/hosts.generated.yaml`**, the `BareMetalHost` objects. The provisioner does not
create them here; it patches one that already exists, found by the `resourceName` of the
payload, which is the name an administrator gave the resource. So a resource in Postgres and
a machine in Kubernetes have to have the same name, and nothing in the system checks that
they do. `generate-hosts.mjs` imports the server list from `seed.mjs` and writes one host
per entry with the same name, which removes the possibility of them disagreeing here. In a
real deployment it is a real risk: renaming a resource silently stops it being provisioned.
`srv-old-12` is skipped because its specifications declare no BMC address.

**`keycloak/import/realm.generated.json`**, the realm. It is derived from the fixture realm
rather than copied, because that file pins the user and group identifiers that seeded
resources and bookings refer to. A separate copy that drifted would produce a stack whose data
points at users who do not exist.

**No schema is loaded.** The Go backend applies its own migrations from `backend/migrations`
at startup, the path a real deployment takes; the Java backend has Hibernate build the tables.

---

## 6. Why webhooks are enabled before seeding

The announcer marks a booking announced whether or not any webhook was configured, and never
looks at it again. If the webhook rows were inserted after seeding, every booking created
during seeding would already be marked, and no delivery would ever go out for them.

---

## 7. The contract check

`contracts/check.mjs` reads every payload the reference receiver stored, groups them by sender
and event type, and compares each against `contracts/provisioner-payload.schema.json`. Both
provisioners in `provisioners/` have a test that fails if their payload model and that file
disagree, so the file is what they accept.

The check reports:

- **members a provisioner requires that the sender did not send**: the delivery would be
  refused with 422;
- **members the sender sent that the contract does not name**: a provisioner ignores them;
- **members the contract names that nobody sends.**

It reads payloads that were really sent rather than constructing them from the sender's code.
Under `--backend java`, the Java backend also sends a notification wrapped in `data` when
something is created; that is not a provisioning delivery, and it is listed as not checked.

Output against either backend today:

```
accepted  event-processor EVENT_START
            sent but not accepted, so silently dropped: operatingSystem, checksumType
accepted but never sent by anybody: imageFormat
```

---

## 8. The tests

### What Playwright is doing here

**It drives a real Chromium browser.** It navigates to http://localhost:23000, types into the
Keycloak login form, clicks, and reads the rendered page. The assertions look at what a
person would see, such as whether `srv-gpu-01` appears on the page, not at HTTP responses.
That is the only way to catch a page that renders nothing because a member was renamed, since
the frontend does not throw when data is missing. It saves the signed-in session after the
first login, so later tests reuse it; that is the `signed in` group.

**It is also a plain test runner** for the two `system` tests, which call the REST API with
`fetch` and run `kubectl` through `docker compose exec`, with no browser involved. One runner
means one command and one report.

When a test fails, Playwright writes a screenshot, a video and a trace into `.playwright/`:

```bash
cd tests/e2e && npx playwright show-trace .playwright/<test-directory>/trace.zip
```

### The three groups

`playwright.config.mjs` defines them.

**`signed in`**: `journeys/signin.setup.mjs` signs in as each of the three users through the
real login form and saves the session to `.playwright/sessions/<user>.json`.

**`journeys`**: files `1-` to `3-` and `6-`, in a real browser with a saved session.

| File | Checks |
|---|---|
| `1-the-lab-is-visible` | The resource explorer shows `srv-gpu-01` and `srv-cpu-04`, shows `rm-srv-01` from the other site, shows `srv-old-12` as in maintenance, and no API call returned 4xx or 5xx. |
| `2-my-bookings-are-mine` | jsmith's bookings page shows their own current booking and not gverdi's booking on the same machine. |
| `3-roles-are-separate` | jsmith is not offered Administration or Dashboard; gverdi is, and it lists the site's machines. |
| `6-a-booking-is-made-in-the-browser` | jsmith books `Ceph pool research` through the calendar's form and cancels it from My Bookings. Both requests carry an `Origin` header and are answered 2xx. This is the only test in which a browser writes, so it is the only one subject to the backend's CORS check on writes. |

**`system`**: files `4-` and `5-`, with no browser and no login. They are a separate group on
purpose: when the backend will not talk to a browser, every test in the other groups fails
at once, and these still run and still explain why.

| File | Checks |
|---|---|
| `4-the-browser-is-allowed-to-ask` | `OPTIONS /api/resources` is answered without a token and with the right CORS headers. |
| `5-a-booking-reaches-the-lab` | A booking patches the `BareMetalHost` with the right image and the owner's key, and leaves the checksum algorithm to Metal3. |

Every browser assertion names a specific string the seed created, such as `srv-gpu-01` or
`Distributed training run`, rather than counting rows. If a response changes shape, the
frontend renders an empty list with no error; a test that counted rows would pass, and one
that looks for `srv-gpu-01` fails.

---

## 9. Current results

All 12 tests pass and the contract check passes, under both `--backend go` and
`--backend java`.

The checksum test failed until the provisioners moved into this repository: the provisioner
wrote `checksumType: sha256` whatever the image was published with, and the seeded
`debian-12` image is published with SHA-512 digests, which Ironic would have refused minutes
after the delivery was accepted. The preflight test exists because the Go backend once
answered the browser's `OPTIONS` request with 401, which made every browser test fail at once;
a request made server to server with a token already attached never shows that.

---

## 10. Reproducing a failed run

Every time the seed produces is derived from one instant, printed at the end of seeding:

```
repeat this exact run with SEED_NOW=2026-09-20T23:18:50.653Z
```

Pass that back as an environment variable to get the same data again. The default is the
current time, because bookings have to be near the present for the calendar and the
announcer to behave normally.

---

## 11. Files

```
run.sh                         the entry point
compose.yaml                   the containers
package.json                   Playwright
playwright.config.mjs          the three test groups

fixtures/webhooks.sql          the two webhook_configs rows
keycloak/build-realm.mjs       adds this stack's redirect address to the fixture realm

kubernetes/baremetalhosts-crd.yaml   vendored from metal3-io/baremetal-operator v0.8.0
kubernetes/generate-hosts.mjs        builds the machine objects from seed.mjs's server list
kubernetes/setup.sh                  installs the definition and the machines into k3s

support/api.mjs                signs in and calls the REST API
support/cluster.mjs            reads BareMetalHost objects out of the cluster
support/pages.mjs              opening the navigation drawer, watching for failed calls

journeys/                      the tests
```

Outside this directory: `tests/fixtures/seed.mjs` and `tests/fixtures/keycloak/realm.json`,
shared with the local stack, and `contracts/`.
