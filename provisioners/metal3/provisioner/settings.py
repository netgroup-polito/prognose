"""Settings, read from the environment once, at startup.

A value that cannot be read stops the service rather than falling back to a default: a
provisioner that guesses wrong acts on real machines.
"""

from __future__ import annotations

import os
from collections.abc import Mapping
from dataclasses import dataclass

import yaml


class SettingsError(Exception):
    pass


HOST_SELECTIONS = ("name", "label")


@dataclass(frozen=True)
class Settings:
    webhook_secret: str
    port: int
    namespace: str
    resource_type: str
    host_selection: str
    host_label: str
    cloud_init_user: str
    extra_cloud_config: dict | None
    require_paused_hosts: bool
    create_missing_hosts: bool
    dry_run: bool
    provisioning_timeout: int
    webhook_log_endpoint: str | None
    notification_endpoint: str | None
    callback_timeout: int
    bmh_group: str
    bmh_version: str
    bmh_plural: str

    @classmethod
    def from_environment(cls, environment: Mapping[str, str] = os.environ) -> Settings:
        read = _Reader(environment)

        settings = cls(
            webhook_secret=read.required("WEBHOOK_SECRET"),
            port=read.number("PORT", 8080),
            namespace=read.text("K8S_NAMESPACE", "default"),
            resource_type=read.text("RESOURCE_TYPE", "Server"),
            host_selection=read.text("HOST_SELECTION", "name"),
            host_label=read.text("HOST_LABEL", "prognose.io/resource"),
            cloud_init_user=read.text("CLOUD_INIT_USER", "prognose"),
            extra_cloud_config=read.cloud_config("CLOUD_CONFIG_FILE"),
            require_paused_hosts=read.switch("REQUIRE_PAUSED_HOSTS", False),
            create_missing_hosts=read.switch("CREATE_MISSING_HOSTS", False),
            dry_run=read.switch("DRY_RUN", False),
            provisioning_timeout=read.number("PROVISIONING_TIMEOUT", 600),
            webhook_log_endpoint=read.optional("WEBHOOK_LOG_ENDPOINT"),
            notification_endpoint=read.optional("NOTIFICATION_ENDPOINT"),
            callback_timeout=read.number("CALLBACK_TIMEOUT", 30),
            bmh_group=read.text("BMH_API_GROUP", "metal3.io"),
            bmh_version=read.text("BMH_API_VERSION", "v1alpha1"),
            bmh_plural=read.text("BMH_PLURAL", "baremetalhosts"),
        )

        if settings.host_selection not in HOST_SELECTIONS:
            read.problems.append(
                f"HOST_SELECTION must be name or label, not {settings.host_selection!r}")
        if settings.create_missing_hosts and not settings.require_paused_hosts:
            read.problems.append(
                "CREATE_MISSING_HOSTS needs REQUIRE_PAUSED_HOSTS: a host this creates is paused, "
                "and one that is not would be a real machine the provisioner is allowed to invent")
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

    def cloud_config(self, name: str) -> dict | None:
        path = self.environment.get(name)
        if not path:
            return None
        try:
            with open(path, encoding="utf-8") as file:
                loaded = yaml.safe_load(file) or {}
        except (OSError, yaml.YAMLError) as failure:
            self.problems.append(f"{name} {path} could not be read: {failure}")
            return None
        if not isinstance(loaded, dict):
            self.problems.append(f"{name} {path} must hold a cloud-config mapping")
            return None
        return loaded
