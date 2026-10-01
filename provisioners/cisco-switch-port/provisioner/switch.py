"""The switch, reached over SSH with Netmiko and driven with Cisco IOS commands.

Switch is what the rest of the provisioner uses. CiscoSwitch talks to a real one; DryRunSwitch
logs what it would have sent; the tests supply a fake. Every value that ends up in a command
has been checked by commands.py first, because the commands are text sent to a device shell.
"""

from __future__ import annotations

import logging
from typing import Protocol

from netmiko import ConnectHandler

from .settings import Settings

logger = logging.getLogger("provisioner")


class SwitchError(Exception):
    pass


class Switch(Protocol):
    def interfaces_on_vlan(self, vlan: int) -> list[str]: ...

    def run(self, commands: list[str]) -> None: ...


class CiscoSwitch:
    def __init__(self, settings: Settings):
        self.connection = {
            "host": settings.switch_host,
            "username": settings.switch_username,
            "password": settings.switch_password,
            "device_type": settings.switch_device_type,
            "port": settings.switch_port,
            "timeout": settings.switch_timeout,
        }

    def interfaces_on_vlan(self, vlan: int) -> list[str]:
        try:
            with ConnectHandler(**self.connection) as device:
                shown = device.send_command(f"show vlan id {vlan}")
        except Exception as failure:
            raise SwitchError(f"could not read VLAN {vlan} from the switch: {failure}") from failure
        return interfaces_in(shown, vlan)

    def run(self, commands: list[str]) -> None:
        try:
            with ConnectHandler(**self.connection) as device:
                device.enable()
                output = device.send_config_set(commands)
                device.save_config()
        except Exception as failure:
            raise SwitchError(f"the switch did not accept the change: {failure}") from failure
        logger.debug("switch answered: %s", output)


class DryRunSwitch:
    def interfaces_on_vlan(self, vlan: int) -> list[str]:
        return []

    def run(self, commands: list[str]) -> None:
        logger.info("dry run: would send %s", commands)


def interfaces_in(shown: str, vlan: int) -> list[str]:
    """The ports listed for a VLAN in the output of `show vlan id`.

    They are read from the Ports column, whose position the header gives, on the VLAN's own
    line and on the lines IOS continues it onto when the list is long.
    """
    if "not found" in shown.lower():
        return []

    column = None
    ports: list[str] = []
    reading = False
    for line in shown.splitlines():
        if column is None:
            if "VLAN" in line and "Ports" in line:
                column = line.index("Ports")
            continue
        if not reading:
            reading = line[:column].split()[:1] == [str(vlan)]
        elif line[:column].strip() or not line.strip():
            break
        if reading:
            ports.extend(port.strip() for port in line[column:].split(",") if port.strip())
    return ports
