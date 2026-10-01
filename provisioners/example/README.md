# Example provisioner

Start here when writing a provisioner for something `provisioners/metal3` and
`provisioners/cisco-switch-port` do not drive: another vendor's switch, a cloud API, a message
posted somewhere.

`app.py` is meant to be read top to bottom and copied. It is also run by the end-to-end
suite, which is how it stays correct: an earlier version had drifted a whole field rename
behind what was sent, and because nothing ran it, nobody found out.

## Getting a delivery

An administrator creates a webhook on the administration page with your provisioner's URL,
and Prognose shows the secret once; or a deployment lists the provisioner in the backend's
PROVISIONERS_FILE. Either way Prognose posts to that URL. There is no registration handshake
and no retry queue you can inspect: if your service is down, the delivery is gone.

```bash
pip install -r requirements.txt
WEBHOOK_SECRET=whatever-the-admin-typed uvicorn app:app --port 8000
```

## The three things a provisioner must do

**Verify the signature first.** Nothing else authenticates a delivery, so the signature is
the only thing between your service and anyone who can reach it. Compute it over the *raw
bytes* you received, never over a re-serialised object, and compare with
`hmac.compare_digest`, on bytes:

```
X-Webhook-Signature: base64(HMAC-SHA256(body, secret))
```

There is no timestamp and no nonce in the signed material, so a captured delivery stays
replayable for ever. Until that changes, do not treat a valid signature as proof the
delivery is recent, and make your handler safe to run twice.

**Validate, and answer 422 when it does not fit.** Prognose logs a refused delivery and
does not send it again. Your reply is the only channel through which a broken payload can be
noticed, so name the fields that were wrong. `contracts/provisioner-payload.schema.json`
describes what is sent.

**Say honestly whether you acted.** A 2xx means you took responsibility for the work.

## The payload shapes

| | Provisioning | Test or notification |
|---|---|---|
| Sent at | `EVENT_START`, `EVENT_END`, `EVENT_DELETED` | the test button on the webhooks page; from the older Java backend also `EVENT_CREATED`, `EVENT_UPDATED`, `RESOURCE_*` |
| Shape | flat | `{eventType, timestamp, webhookId, data: {…}}` |
| Carries `eventId` | yes | **no** |
| Means | *do the work now* | *nothing to do* |

Only the flat one provisions. It is the one that carries `sshKeys`, `imageUrl` and
`resourceName`. `data` in the other shape has no fixed members; read it defensively or not
at all.

## Finding the machine

`resourceName` is the machine's name as an administrator typed it. The Metal3 provisioner
looks up a `BareMetalHost` by exactly that string, or by a label carrying it. Nothing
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

And, for the end-to-end suite only; a real provisioner needs none of these:

| | |
|---|---|
| `GET /deliveries` | everything accepted so far |
| `DELETE /deliveries` | forget them |
| `POST /control/respond-with/{status}` | answer every delivery with this status, to test what the sender does when refused |
