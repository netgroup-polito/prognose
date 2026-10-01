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
from .hosts import Cluster, KubernetesCluster
from .payload import Delivery
from .settings import Settings

logger = logging.getLogger("provisioner")


def create_app(settings: Settings, cluster: Cluster | None, callbacks: Callbacks,
               provisioner: Provisioner | None = None) -> FastAPI:
    provisioner = provisioner or Provisioner(settings, cluster, callbacks)
    app = FastAPI(title="Prognose Metal3 provisioner", docs_url=None, redoc_url=None)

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
    cluster = None if settings.dry_run else KubernetesCluster(settings)
    callbacks = Callbacks(settings.webhook_secret, settings.webhook_log_endpoint,
                          settings.notification_endpoint, settings.callback_timeout)
    logger.info("serving %r hosts in namespace %r, selected by %s%s%s%s",
                settings.resource_type, settings.namespace, settings.host_selection,
                ", only paused hosts" if settings.require_paused_hosts else "",
                ", creating missing hosts" if settings.create_missing_hosts else "",
                ", dry run" if settings.dry_run else "")
    return create_app(settings, cluster, callbacks)
