"""The two calls a provisioner makes back to Prognose.

One reports what happened to a delivery, which appears under the webhook's logs. The other
puts a notification in front of the person who booked. Both are signed with the same secret
as the deliveries, and both are optional: with no address configured, nothing is sent.
"""

from __future__ import annotations

import json
import logging

import requests

from . import signatures

logger = logging.getLogger("provisioner")


class Callbacks:
    def __init__(self, secret: str, log_endpoint: str | None, notification_endpoint: str | None,
                 timeout: int, session: requests.Session | None = None):
        self.secret = secret
        self.log_endpoint = log_endpoint
        self.notification_endpoint = notification_endpoint
        self.timeout = timeout
        self.session = session or requests.Session()

    @property
    def configured(self) -> bool:
        return bool(self.log_endpoint or self.notification_endpoint)

    def report(self, webhook_id: int, event_type: str, succeeded: bool, payload: str,
               response: str, status_code: int | None = None,
               resource_id: int | None = None) -> None:
        if not self.log_endpoint:
            return
        self._send(self.log_endpoint, {
            "webhookId": str(webhook_id),
            "eventType": event_type,
            "payload": payload,
            "success": succeeded,
            "statusCode": status_code,
            "response": response,
            "retryCount": 0,
            "resourceId": resource_id,
        })

    def notify(self, webhook_id: int, user_id: str | None, message: str, kind: str) -> None:
        if not self.notification_endpoint or not user_id:
            return
        self._send(self.notification_endpoint, {
            "webhookId": str(webhook_id),
            "userId": user_id,
            "message": message,
            "type": kind,
        })

    def _send(self, endpoint: str, body: dict) -> None:
        raw = json.dumps(body, separators=(",", ":")).encode("utf-8")
        headers = {"Content-Type": "application/json",
                   signatures.HEADER: signatures.sign(raw, self.secret)}
        try:
            answer = self.session.post(endpoint, data=raw, headers=headers, timeout=self.timeout)
            answer.raise_for_status()
        except requests.RequestException as failure:
            logger.warning("could not call back %s: %s", endpoint, failure)
