"""What a delivery does to a switch port.

A booking starting puts the port named by the resource on the VLAN the booking asks for,
creating the VLAN if need be. A booking ending, or being cancelled while under way, puts the
port back on the default VLAN.
"""

from __future__ import annotations

import logging
from dataclasses import dataclass

from . import commands
from .callbacks import Callbacks
from .commands import Unacceptable
from .payload import EVENT_DELETED, EVENT_END, EVENT_START, Delivery
from .settings import Settings
from .switch import Switch, SwitchError

logger = logging.getLogger("provisioner")


@dataclass
class Outcome:
    status: int
    result: str
    message: str

    def body(self) -> dict:
        return {"status": self.result, "message": self.message}


class Provisioner:
    def __init__(self, settings: Settings, switch: Switch, callbacks: Callbacks):
        self.settings = settings
        self.switch = switch
        self.callbacks = callbacks

    def handle(self, delivery: Delivery, raw: str) -> Outcome:
        if delivery.resource_type != self.settings.resource_type:
            return Outcome(200, "ignored", f"{delivery.resource_type!r} is not {self.settings.resource_type!r}")

        try:
            if delivery.event_type == EVENT_START:
                outcome = self._reserve(delivery)
            elif delivery.event_type == EVENT_END:
                outcome = self._release(delivery)
            elif delivery.event_type == EVENT_DELETED:
                if not delivery.is_under_way():
                    return Outcome(200, "ignored", "the booking was not under way, so there is nothing to release")
                outcome = self._release(delivery)
            else:
                return Outcome(200, "ignored", f"{delivery.event_type} needs no action")
        except (Unacceptable, SwitchError) as failure:
            status = 422 if isinstance(failure, Unacceptable) else 502
            logger.error("%s for %s failed: %s", delivery.event_type, delivery.resource_name, failure)
            self.callbacks.report(delivery.webhook_id, delivery.event_type, False, raw, str(failure),
                                  status, delivery.resource_id)
            if delivery.event_type == EVENT_START:
                self.callbacks.notify(delivery.webhook_id, delivery.user_id,
                                      f"{delivery.resource_name} could not be set up: {failure}", "ERROR")
            return Outcome(status, "failed", str(failure))

        self.callbacks.report(delivery.webhook_id, delivery.event_type, True, raw, outcome.message,
                              outcome.status, delivery.resource_id)
        return outcome

    def _reserve(self, delivery: Delivery) -> Outcome:
        interface = commands.interface_from(delivery.resource_name)
        vlan = commands.vlan_from(delivery.custom_parameters)

        # Not a refusal: somebody may have booked two ports on purpose. The booker is told, so
        # a VLAN shared by mistake does not go unnoticed.
        sharing = [port for port in self.switch.interfaces_on_vlan(vlan) if port != interface]
        if sharing:
            self.callbacks.notify(delivery.webhook_id, delivery.user_id,
                                  f"VLAN {vlan}, asked for on {interface}, is already used by {', '.join(sharing)}.",
                                  "WARNING")

        name = commands.vlan_name(self.settings.vlan_name_prefix, delivery.username, vlan)
        self.switch.run(commands.put_on_vlan(interface, vlan, name))
        self.callbacks.notify(delivery.webhook_id, delivery.user_id,
                              f"{interface} is on VLAN {vlan} until your booking ends.", "SUCCESS")
        return Outcome(200, "success", f"{interface} is on VLAN {vlan}")

    def _release(self, delivery: Delivery) -> Outcome:
        interface = commands.interface_from(delivery.resource_name)
        self.switch.run(commands.put_on_vlan(interface, self.settings.default_vlan))
        return Outcome(200, "success", f"{interface} is back on VLAN {self.settings.default_vlan}")
