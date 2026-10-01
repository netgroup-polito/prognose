"""What a delivery does to a BareMetalHost.

A booking starting sets the host's image, points it at a cloud-config holding the booker's
public keys, and powers it on. A booking ending, or being cancelled while under way, clears
the image and powers it off, which Metal3 answers by deprovisioning the machine.
"""

from __future__ import annotations

import copy
import logging
import threading
import time
from collections.abc import Callable
from dataclasses import dataclass

import yaml

from . import hosts
from .callbacks import Callbacks
from .hosts import Cluster, ClusterError
from .payload import EVENT_DELETED, EVENT_END, EVENT_START, Delivery
from .settings import Settings

logger = logging.getLogger("provisioner")

MONITOR_INTERVAL_SECONDS = 10


@dataclass
class Outcome:
    status: int
    result: str
    message: str

    def body(self) -> dict:
        return {"status": self.result, "message": self.message}


class Refused(Exception):
    def __init__(self, status: int, message: str):
        super().__init__(message)
        self.status = status
        self.message = message


def image_format_of(delivery: Delivery) -> str:
    """The format Metal3 is told the image is in.

    Prognose does not record a format, so it is inferred from the address. A raw image whose
    address ends in anything else is therefore written as if it were one of these.
    """
    if delivery.image_format:
        return delivery.image_format
    address = (delivery.image_url or "").lower().split("?")[0]
    if address.endswith((".qcow2", ".img")):
        return "qcow2"
    if address.endswith(".vmdk"):
        return "vmdk"
    return "raw"


def is_installer_image(delivery: Delivery) -> bool:
    """Whether the image is an ISO, which Metal3 cannot write to a disk.

    Metal3's live-iso format boots the ISO instead of installing anything, so every restart
    loses what the user did. That has to be chosen deliberately, and nothing in a delivery
    says it was.
    """
    return not delivery.image_format and (delivery.image_url or "").lower().split("?")[0].endswith(".iso")


def cloud_config_for(settings: Settings, keys: list[str]) -> str:
    config = copy.deepcopy(settings.extra_cloud_config) if settings.extra_cloud_config else {}
    users = config.setdefault("users", [])
    users.append({
        "name": settings.cloud_init_user,
        "lock_passwd": True,
        "sudo": "ALL=(ALL) NOPASSWD:ALL",
        "shell": "/bin/bash",
        "ssh_authorized_keys": list(keys),
    })
    return "#cloud-config\n" + yaml.safe_dump(config, default_flow_style=False, sort_keys=False)


def provision_patch(settings: Settings, delivery: Delivery, user_data: str) -> dict:
    # "auto" rather than a named algorithm: Prognose records where the digests are, not which
    # algorithm made them, and Metal3 can tell from the digest itself. Leaving the member out
    # is not the same thing, because Metal3 then assumes MD5.
    return {
        "spec": {
            "online": True,
            "image": {
                "url": delivery.image_url,
                "checksum": delivery.checksum_url,
                "checksumType": "auto",
                "format": image_format_of(delivery),
            },
            "userData": {"name": user_data, "namespace": settings.namespace},
        }
    }


RELEASE_PATCH = {"spec": {"online": False, "image": None, "userData": None}}


class Provisioner:
    def __init__(self, settings: Settings, cluster: Cluster | None, callbacks: Callbacks,
                 start_monitor: Callable[[Callable[[], None]], None] | None = None):
        self.settings = settings
        self.cluster = cluster
        self.callbacks = callbacks
        self.start_monitor = start_monitor or _in_background

    def handle(self, delivery: Delivery, raw: str) -> Outcome:
        if delivery.resource_type != self.settings.resource_type:
            return Outcome(200, "ignored", f"{delivery.resource_type!r} is not {self.settings.resource_type!r}")

        try:
            if delivery.event_type == EVENT_START:
                outcome = self._provision(delivery)
            elif delivery.event_type == EVENT_END:
                outcome = self._release(delivery)
            elif delivery.event_type == EVENT_DELETED:
                if not delivery.is_under_way():
                    return Outcome(200, "ignored", "the booking was not under way, so there is nothing to release")
                outcome = self._release(delivery)
            else:
                return Outcome(200, "ignored", f"{delivery.event_type} needs no action")
        except (Refused, ClusterError) as failure:
            status = failure.status if isinstance(failure, Refused) else 502
            logger.error("%s for %s failed: %s", delivery.event_type, delivery.resource_name, failure)
            self.callbacks.report(delivery.webhook_id, delivery.event_type, False, raw, str(failure),
                                  status, delivery.resource_id)
            return Outcome(status, "failed", str(failure))

        self.callbacks.report(delivery.webhook_id, delivery.event_type, True, raw, outcome.message,
                              outcome.status, delivery.resource_id)
        return outcome

    def _host(self, delivery: Delivery) -> dict:
        found = self.cluster.find_host(delivery.resource_name)
        if found is None:
            if not self.settings.create_missing_hosts:
                raise Refused(404, f"no BareMetalHost for {delivery.resource_name!r} in {self.settings.namespace!r}")
            logger.info("created a paused host for %s", delivery.resource_name)
            found = self.cluster.create_paused_host(delivery.resource_name)

        if self.settings.require_paused_hosts and not hosts.is_paused(found):
            raise Refused(409, f"BareMetalHost {hosts.host_name(found)!r} is not paused, and this provisioner "
                               f"only changes hosts annotated {hosts.PAUSED_ANNOTATION}")
        return found

    def _provision(self, delivery: Delivery) -> Outcome:
        if not delivery.image_url or not delivery.checksum_url:
            raise Refused(422, f"the booking of {delivery.resource_name!r} names no image or no checksum address")
        if is_installer_image(delivery):
            raise Refused(422, f"{delivery.image_url} is an ISO, which Metal3 can boot but not install")
        if not delivery.ssh_keys:
            logger.warning("%s is being provisioned for somebody with no public keys", delivery.resource_name)

        cloud_config = cloud_config_for(self.settings, delivery.ssh_keys)

        if self.settings.dry_run:
            patch = provision_patch(self.settings, delivery, hosts.user_data_name(delivery.resource_name))
            logger.info("dry run: would write the cloud-config and patch %s with %s", delivery.resource_name, patch)
            return Outcome(200, "success", f"dry run: {delivery.resource_name} would be provisioned")

        name = hosts.host_name(self._host(delivery))
        user_data = self.cluster.write_user_data(name, cloud_config)
        self.cluster.patch_host(name, provision_patch(self.settings, delivery, user_data))
        logger.info("provisioning %s with %s", name, delivery.image_url)

        if self.callbacks.configured and delivery.user_id:
            self.start_monitor(lambda: self._watch_provisioning(delivery, name))
        return Outcome(200, "success", f"provisioning of {name} has started")

    def _release(self, delivery: Delivery) -> Outcome:
        if self.settings.dry_run:
            logger.info("dry run: would patch %s with %s", delivery.resource_name, RELEASE_PATCH)
            return Outcome(200, "success", f"dry run: {delivery.resource_name} would be released")

        name = hosts.host_name(self._host(delivery))
        self.cluster.patch_host(name, RELEASE_PATCH)
        logger.info("releasing %s", name)
        return Outcome(200, "success", f"{name} is being released")

    def _watch_provisioning(self, delivery: Delivery, name: str) -> None:
        deadline = time.monotonic() + self.settings.provisioning_timeout
        state = None
        while time.monotonic() < deadline:
            try:
                state = self.cluster.provisioning_state(name)
            except ClusterError as failure:
                logger.warning("%s", failure)
            if state in ("provisioned", "error", "failed"):
                break
            time.sleep(MONITOR_INTERVAL_SECONDS)

        if state == "provisioned":
            message = (f"{delivery.resource_name} is installed and starting up. Once it has booted, "
                       f"log in over SSH as {self.settings.cloud_init_user} with one of your keys.")
            self.callbacks.notify(delivery.webhook_id, delivery.user_id, message, "SUCCESS")
        else:
            reason = f"it reached {state}" if state else "it did not finish in time"
            message = f"{delivery.resource_name} could not be installed: {reason}."
            self.callbacks.notify(delivery.webhook_id, delivery.user_id, message, "ERROR")
        logger.info("provisioning of %s ended in state %s", name, state)


def _in_background(work: Callable[[], None]) -> None:
    threading.Thread(target=work, daemon=True).start()
