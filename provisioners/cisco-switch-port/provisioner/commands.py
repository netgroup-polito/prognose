"""The IOS commands a booking turns into, built only from values that have been checked.

The VLAN comes from the booking's custom parameters and the interface from the resource's
name, and both end up as text in a device shell. So the VLAN has to be a number in the range
IOS allows, and the interface has to look like an interface name and nothing else: a value
such as "10\\nno ip routing" would otherwise run a second command.
"""

from __future__ import annotations

import json
import re


class Unacceptable(Exception):
    pass


INTERFACE = re.compile(r"^[A-Za-z][A-Za-z-]*\d+(?:[/:.]\d+)*$")
NAME_CHARACTER = re.compile(r"[^A-Za-z0-9_.-]")


def vlan_from(custom_parameters: str | None) -> int:
    try:
        parameters = json.loads(custom_parameters) if custom_parameters else {}
    except json.JSONDecodeError as failure:
        raise Unacceptable(f"the booking's custom parameters are not JSON: {failure}") from failure
    if not isinstance(parameters, dict) or "vlan_id" not in parameters:
        raise Unacceptable("the booking's custom parameters name no vlan_id")

    raw = parameters["vlan_id"]
    text = str(raw).strip()
    if isinstance(raw, bool) or not text.isdigit() or not 1 <= int(text) <= 4094:
        raise Unacceptable(f"vlan_id must be a number from 1 to 4094, not {raw!r}")
    return int(text)


def interface_from(resource_name: str) -> str:
    if not INTERFACE.match(resource_name):
        raise Unacceptable(f"{resource_name!r} is not an interface name such as GigabitEthernet1/0/1 or Hu1/0/24")
    return resource_name


def vlan_name(prefix: str, username: str | None, vlan: int) -> str:
    owner = NAME_CHARACTER.sub("-", username or "unknown")
    return f"{NAME_CHARACTER.sub('-', prefix)}-{owner}-{vlan}"[:32]


def put_on_vlan(interface: str, vlan: int, name: str | None = None) -> list[str]:
    commands = [f"vlan {vlan}", f"name {name}", "exit"] if name else []
    return commands + [
        f"interface {interface}",
        "switchport mode access",
        f"switchport access vlan {vlan}",
        "no shutdown",
        "exit",
    ]
