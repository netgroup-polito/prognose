"""A worked example of a provisioner for Prognose.

Copy this file as the starting point for a new provisioner. It does the three things every
provisioner has to do, in the order they have to be done:

  1. verify the signature, before reading the body as anything but bytes;
  2. validate the payload, and refuse it if it does not match;
  3. act, and say so honestly in the response.

Step 1 is the one most often skipped. Nothing else authenticates the delivery, so the
signature is the only check on who may call this endpoint. The same shared secret also
authenticates the two endpoints a provisioner calls back (``/api/notifications/webhook`` and
``/api/webhooks/log``), which take no token, so a provisioner that leaks or ignores it weakens
Prognose as well.

The end-to-end suite also runs this service and reads back what it was sent, to check the
payloads against contracts/provisioner-payload.schema.json. Those parts are marked below; a
real provisioner does not need them.

Run it:  uvicorn app:app --host 0.0.0.0 --port 8000
Settings: WEBHOOK_SECRET (required in production; without it every delivery is refused)
"""

from __future__ import annotations

import base64
import hashlib
import hmac
import json
import logging
import os
from datetime import datetime
from typing import Any, List, Optional

from fastapi import FastAPI, Header, HTTPException, Request
from fastapi.responses import JSONResponse
from pydantic import BaseModel, ConfigDict, Field, ValidationError

logging.basicConfig(level=os.environ.get("LOG_LEVEL", "INFO"))
logger = logging.getLogger("provisioner")

WEBHOOK_SECRET = os.environ.get("WEBHOOK_SECRET", "")

app = FastAPI(
    title="Prognose example provisioner",
    description=__doc__,
    version="2.0.0",
)


# --------------------------------------------------------------------------------------
# The payloads
#
# A provisioner is sent one shape, flat, at EVENT_START, EVENT_END and EVENT_DELETED: the
# deliveries that provision and release machines, carrying eventId, resourceName, sshKeys and
# imageUrl.
#
# Two other shapes arrive wrapped as {eventType, timestamp, webhookId, data: {...}}: the test
# delivery an administrator sends from the webhooks page, and, from the older Java backend
# only, a notification at EVENT_CREATED, EVENT_UPDATED and the RESOURCE_* events, where data
# is a serialised database row. Neither is an instruction to provision.
# --------------------------------------------------------------------------------------


class ProvisioningDelivery(BaseModel):
    """A booking starting, ending or being cancelled. The required members are the ones the
    provisioners in this repository require."""

    model_config = ConfigDict(populate_by_name=True)

    eventType: str
    timestamp: datetime
    eventId: str
    webhookId: int
    eventStart: datetime
    eventEnd: datetime
    resourceId: int
    resourceName: str
    resourceType: str

    userId: Optional[str] = None
    username: Optional[str] = None
    email: Optional[str] = None
    sshKeys: List[str] = Field(default_factory=list)
    operatingSystem: Optional[str] = None
    imageUrl: Optional[str] = None
    checksumUrl: Optional[str] = None
    checksumType: Optional[str] = None
    eventTitle: Optional[str] = None
    eventDescription: Optional[str] = None
    customParameters: Optional[str] = None
    resourceSpecs: Optional[str] = None
    resourceLocation: Optional[str] = None
    siteId: Optional[str] = None
    siteName: Optional[str] = None


class NotificationDelivery(BaseModel):
    """A test delivery or a notification. ``data`` has no fixed shape."""

    model_config = ConfigDict(populate_by_name=True)

    eventType: str
    timestamp: datetime
    webhookId: Optional[str] = None
    data: Any = None


# --------------------------------------------------------------------------------------
# Signature
# --------------------------------------------------------------------------------------


def signature_for(body: bytes, secret: str) -> str:
    """Returns the signature a sender puts in X-Webhook-Signature for this exact body.

    Base64 of HMAC-SHA256 over the raw bytes — not over a re-serialised object, which would
    differ in whitespace and key order and never match.
    """
    return base64.b64encode(hmac.new(secret.encode(), body, hashlib.sha256).digest()).decode()


def require_valid_signature(body: bytes, offered: Optional[str]) -> None:
    """Refuses the delivery unless the signature matches. Call this first, always."""
    if not WEBHOOK_SECRET:
        raise HTTPException(status_code=500, detail="WEBHOOK_SECRET is not configured, so nothing can be trusted")
    if not offered:
        raise HTTPException(status_code=401, detail="X-Webhook-Signature is missing")
    # compare_digest, not ==, so the comparison does not leak the secret by timing; and on
    # bytes, because given text with a character outside ASCII it raises instead of failing.
    if not hmac.compare_digest(signature_for(body, WEBHOOK_SECRET).encode(), offered.encode()):
        raise HTTPException(status_code=401, detail="X-Webhook-Signature does not match the body")


# --------------------------------------------------------------------------------------
# The endpoint
# --------------------------------------------------------------------------------------


@app.post("/webhook", status_code=200)
async def receive(request: Request, x_webhook_signature: Optional[str] = Header(default=None)):
    """Receives a delivery: verify, validate, then act."""
    body = await request.body()
    require_valid_signature(body, x_webhook_signature)

    try:
        document = json.loads(body)
    except json.JSONDecodeError as problem:
        raise HTTPException(status_code=400, detail=f"body is not JSON: {problem}")

    # Which shape is it? Only the flat one provisions; the others wrap their content in data.
    is_provisioning = "data" not in document
    model = ProvisioningDelivery if is_provisioning else NotificationDelivery

    try:
        delivery = model.model_validate(document)
    except ValidationError as problem:
        # 422 with the offending fields named. A sender that gets this back has a bug, and
        # the reply is the only chance it has to find out.
        raise HTTPException(status_code=422, detail=problem.errors(include_url=False))

    logger.info(
        "accepted %s from webhook %s%s",
        delivery.eventType,
        delivery.webhookId,
        f" for {delivery.resourceName}" if is_provisioning else "",
    )

    _record(document)
    return {"accepted": True, "eventType": delivery.eventType}


@app.get("/healthz")
async def healthz():
    return {"status": "UP"}


# --------------------------------------------------------------------------------------
# Below here is for the end-to-end suite, not for a real provisioner.
#
# An example that nothing ever runs goes out of date: the previous version of this file was
# still looking for a field that had been renamed, and nothing reported it. The suite sends
# real payloads here and reads them back, so the example is exercised on every run.
# --------------------------------------------------------------------------------------

_deliveries: List[dict] = []
_respond_with: Optional[int] = None


def _record(document: dict) -> None:
    _deliveries.append(document)


@app.middleware("http")
async def _fail_on_demand(request: Request, call_next):
    """Lets a test make deliveries fail, to check what the sender does about it."""
    if _respond_with is not None and request.url.path == "/webhook":
        return JSONResponse(status_code=_respond_with, content={"detail": "refused on purpose"})
    return await call_next(request)


@app.get("/deliveries")
async def deliveries():
    return {"count": len(_deliveries), "deliveries": _deliveries}


@app.delete("/deliveries")
async def forget_deliveries():
    _deliveries.clear()
    return {"count": 0}


@app.post("/control/respond-with/{status_code}")
async def respond_with(status_code: int):
    global _respond_with
    _respond_with = None if status_code == 200 else status_code
    return {"respondingWith": _respond_with or 200}
