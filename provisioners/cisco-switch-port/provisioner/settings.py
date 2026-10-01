"""Settings, read from the environment once, at startup.

One instance drives one switch. A value that cannot be read stops the service rather than
falling back to a default: a provisioner that guesses wrong reconfigures a real network.
"""

from __future__ import annotations

import os
from collections.abc import Mapping
from dataclasses import dataclass


class SettingsError(Exception):
    pass


@dataclass(frozen=True)
class Settings:
    webhook_secret: str
    port: int
    resource_type: str
    default_vlan: int
    vlan_name_prefix: str
    dry_run: bool
    switch_host: str | None
    switch_username: str | None
    switch_password: str | None
    switch_device_type: str
    switch_port: int
    switch_timeout: int
    webhook_log_endpoint: str | None
    notification_endpoint: str | None
    callback_timeout: int

    @classmethod
    def from_environment(cls, environment: Mapping[str, str] = os.environ) -> Settings:
        read = _Reader(environment)
        dry_run = read.switch("DRY_RUN", False)

        # A dry run opens no connection, so it can run without the switch's credentials.
        switch_value = read.optional if dry_run else read.required

        settings = cls(
            webhook_secret=read.required("WEBHOOK_SECRET"),
            port=read.number("PORT", 8080),
            resource_type=read.text("RESOURCE_TYPE", "Switch Port"),
            default_vlan=read.number("DEFAULT_VLAN_ID", 100),
            vlan_name_prefix=read.text("VLAN_NAME_PREFIX", "prognose"),
            dry_run=dry_run,
            switch_host=switch_value("SWITCH_HOST"),
            switch_username=switch_value("SWITCH_USERNAME"),
            switch_password=switch_value("SWITCH_PASSWORD"),
            switch_device_type=read.text("SWITCH_DEVICE_TYPE", "cisco_ios"),
            switch_port=read.number("SWITCH_PORT", 22),
            switch_timeout=read.number("SWITCH_TIMEOUT", 30),
            webhook_log_endpoint=read.optional("WEBHOOK_LOG_ENDPOINT"),
            notification_endpoint=read.optional("NOTIFICATION_ENDPOINT"),
            callback_timeout=read.number("CALLBACK_TIMEOUT", 30),
        )

        if not 1 <= settings.default_vlan <= 4094:
            read.problems.append(f"DEFAULT_VLAN_ID must be between 1 and 4094, not {settings.default_vlan}")
        if read.problems:
            raise SettingsError("; ".join(read.problems))
        return settings


class _Reader:
    def __init__(self, environment: Mapping[str, str]):
        self.environment = environment
        self.problems: list[str] = []

    def optional(self, name: str) -> str | None:
        return self.environment.get(name) or None

    def text(self, name: str, default: str) -> str:
        return self.environment.get(name) or default

    def required(self, name: str) -> str:
        value = self.environment.get(name)
        if not value:
            self.problems.append(f"{name} is required")
            return ""
        return value

    def number(self, name: str, default: int) -> int:
        raw = self.environment.get(name)
        if not raw:
            return default
        try:
            value = int(raw)
        except ValueError:
            self.problems.append(f"{name} must be a whole number, not {raw!r}")
            return default
        if value <= 0:
            self.problems.append(f"{name} must be greater than zero, not {raw!r}")
        return value

    def switch(self, name: str, default: bool) -> bool:
        raw = self.environment.get(name)
        if not raw:
            return default
        lowered = raw.strip().lower()
        if lowered in ("1", "true", "yes", "on"):
            return True
        if lowered in ("0", "false", "no", "off"):
            return False
        self.problems.append(f"{name} must be true or false, not {raw!r}")
        return default
