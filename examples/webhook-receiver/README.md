# Webhook receiver — worked example

Start here when writing a service that reacts to bookings: a machine being provisioned, a
switch port being moved onto a VLAN, a message being posted somewhere.

`app.py` is meant to be read top to bottom and copied. It is also run by the integration
suite, which is how it stays correct — the previous version of this file had drifted a
whole field rename behind the senders, and because nothing ran it, nobody found out.

## Getting a delivery

An administrator creates a webhook in the UI with a URL and a secret, and the system posts
to that URL. There is no registration handshake and no retry queue you can inspect: if your
service is down, the delivery is gone.

```bash
pip install -r requirements.txt
WEBHOOK_SECRET=whatever-the-admin-typed uvicorn app:app --port 8000
```

## The three things a receiver must do

**Verify the signature first.** The endpoint is unauthenticated — the backend lists these
paths as `permitAll` — so the signature is the only thing between your service and anyone
who can reach it. Compute it over the *raw bytes* you received, never over a re-serialised
object, and compare with `hmac.compare_digest`:

```
X-Webhook-Signature: base64(HMAC-SHA256(body, secret))
```

There is no timestamp and no nonce in the signed material, so a captured delivery stays
replayable for ever. Until that changes, do not treat a valid signature as proof the
delivery is recent, and make your handler safe to run twice.

**Validate, and answer 422 when it does not fit.** The senders fire and forget. Your reply
is the only channel through which a broken payload can ever be noticed, so name the fields
that were wrong.

**Say honestly whether you acted.** A 2xx means you took responsibility for the work.

## The two payload shapes

This catches people out. There are two senders and they do not agree.

| | Event processor | Backend |
|---|---|---|
| Sent at | `EVENT_START`, `EVENT_END`, `EVENT_DELETED` | `EVENT_CREATED`, `EVENT_UPDATED`, `RESOURCE_*` |
| Shape | flat | `{eventType, timestamp, webhookId, data: {…}}` |
| Carries `eventId` | yes | **no** |
| Means | *do the work now* | *something was booked* |

Only the flat one provisions. It is the one that carries `sshKeys`, `imageUrl` and
`resourceName`, and it is the only one the provisioning receiver accepts — it requires
`eventId`, so the backend's deliveries are refused with 422.

`data` in the backend's shape is a serialised database row, not a designed payload, so its
members can change when the database changes. Read it defensively or not at all.

## Finding the machine

`resourceName` is the machine's name as an administrator typed it into the UI. The
provisioning receiver looks up a Metal³ `BareMetalHost` by exactly that string. Nothing
checks the two agree, so a resource renamed in the UI stops provisioning silently.

The address is not a field. It is a substring of `resourceSpecs`, which is free text:

```
cpu: 2 x AMD EPYC 7763; ram: 512 GB; ip: 10.0.12.11; bmc: 10.0.13.11
```

## Endpoints

| | |
|---|---|
| `POST /webhook` | a delivery |
| `GET /healthz` | liveness |

And, for the integration suite only — a real receiver needs none of these:

| | |
|---|---|
| `GET /deliveries` | everything accepted so far |
| `DELETE /deliveries` | forget them |
| `POST /control/respond-with/{status}` | answer every delivery with this status, to test what the sender does when refused |
