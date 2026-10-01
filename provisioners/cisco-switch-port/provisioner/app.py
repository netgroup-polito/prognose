"""The HTTP service: one endpoint Prognose delivers to, and one for health checks."""

from __future__ import annotations

import logging
import os

from fastapi import FastAPI, Request
from fastapi.concurrency import run_in_threadpool
from fastapi.responses import JSONResponse
from pydantic import ValidationError

from . import signatures
from .actions import Provisioner
from .callbacks import Callbacks
from .payload import Delivery
from .settings import Settings
from .switch import CiscoSwitch, DryRunSwitch, Switch

logger = logging.getLogger("provisioner")


def create_app(settings: Settings, switch: Switch, callbacks: Callbacks,
               provisioner: Provisioner | None = None) -> FastAPI:
    provisioner = provisioner or Provisioner(settings, switch, callbacks)
    app = FastAPI(title="Prognose Cisco switch port provisioner", docs_url=None, redoc_url=None)

    @app.post("/webhook")
    async def receive(request: Request) -> JSONResponse:
        raw = await request.body()
        if not signatures.holds(raw, settings.webhook_secret, request.headers.get(signatures.HEADER)):
            return JSONResponse({"status": "refused", "message": "the signature does not match"}, status_code=401)

        try:
            delivery = Delivery.model_validate_json(raw)
        except ValidationError as failure:
            return JSONResponse({"status": "refused", "message": "the payload is not a delivery",
                                 "errors": failure.errors(include_url=False, include_input=False)},
                                status_code=422)

        outcome = await run_in_threadpool(provisioner.handle, delivery, raw.decode("utf-8"))
        return JSONResponse(outcome.body(), status_code=outcome.status)

    @app.get("/healthz")
    def healthy() -> dict:
        return {"status": "healthy"}

    return app


def build() -> FastAPI:
    logging.basicConfig(level=os.environ.get("LOG_LEVEL", "INFO").upper(),
                        format="%(asctime)s %(levelname)s %(name)s %(message)s")
    settings = Settings.from_environment()
    switch = DryRunSwitch() if settings.dry_run else CiscoSwitch(settings)
    callbacks = Callbacks(settings.webhook_secret, settings.webhook_log_endpoint,
                          settings.notification_endpoint, settings.callback_timeout)
    logger.info("serving %r resources on %s, default VLAN %d%s", settings.resource_type,
                settings.switch_host or "no switch", settings.default_vlan,
                ", dry run" if settings.dry_run else "")
    return create_app(settings, switch, callbacks)
