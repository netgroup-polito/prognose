"""The signature on everything exchanged with Prognose, in both directions.

It is the base64 HMAC-SHA256 of the exact bytes of the body, under the secret the provisioner
and Prognose share, carried in X-Webhook-Signature. It has to be checked over the bytes as
received, before they are parsed: parsing and serialising again can change them.
"""

from __future__ import annotations

import base64
import hashlib
import hmac

HEADER = "X-Webhook-Signature"


def sign(body: bytes, secret: str) -> str:
    digest = hmac.new(secret.encode("utf-8"), body, hashlib.sha256).digest()
    return base64.b64encode(digest).decode("ascii")


def holds(body: bytes, secret: str, signature: str | None) -> bool:
    if not signature:
        return False
    # As bytes: compared as text, a signature with a character outside ASCII raises instead
    # of failing to match.
    return hmac.compare_digest(sign(body, secret).encode("ascii"), signature.encode("utf-8"))
