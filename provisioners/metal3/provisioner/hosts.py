"""The BareMetalHost objects this provisioner reads and writes, and nothing else.

Cluster is what the rest of the provisioner uses. KubernetesCluster is the real one; the
tests supply a fake. Every call is confined to the one namespace in the settings, so the
provisioner needs a Role there and no ClusterRole.
"""

from __future__ import annotations

from typing import Protocol

from kubernetes import client
from kubernetes import config as kubernetes_config
from kubernetes.client.rest import ApiException

from .settings import Settings

PAUSED_ANNOTATION = "baremetalhost.metal3.io/paused"


class ClusterError(Exception):
    pass


class Cluster(Protocol):
    def find_host(self, resource_name: str) -> dict | None: ...

    def create_paused_host(self, resource_name: str) -> dict: ...

    def patch_host(self, host_name: str, patch: dict) -> None: ...

    def write_user_data(self, host_name: str, cloud_config: str) -> str: ...

    def provisioning_state(self, host_name: str) -> str | None: ...


def host_name(host: dict) -> str:
    return host["metadata"]["name"]


def is_paused(host: dict) -> bool:
    return PAUSED_ANNOTATION in (host.get("metadata", {}).get("annotations") or {})


def user_data_name(host_name: str) -> str:
    return f"{host_name}-userdata"


class KubernetesCluster:
    def __init__(self, settings: Settings):
        try:
            kubernetes_config.load_incluster_config()
        except kubernetes_config.ConfigException:
            kubernetes_config.load_kube_config()
        self.settings = settings
        self.objects = client.CustomObjectsApi()
        self.core = client.CoreV1Api()

    def _coordinates(self) -> dict:
        return {"group": self.settings.bmh_group, "version": self.settings.bmh_version,
                "namespace": self.settings.namespace, "plural": self.settings.bmh_plural}

    def find_host(self, resource_name: str) -> dict | None:
        try:
            if self.settings.host_selection == "name":
                return self.objects.get_namespaced_custom_object(name=resource_name, **self._coordinates())

            found = self.objects.list_namespaced_custom_object(
                label_selector=f"{self.settings.host_label}={resource_name}", **self._coordinates())
        except ApiException as failure:
            if failure.status == 404:
                return None
            raise ClusterError(f"could not look up the host for {resource_name!r}: {failure.reason}") from failure

        items = found.get("items", [])
        if len(items) > 1:
            names = ", ".join(host_name(item) for item in items)
            raise ClusterError(f"{len(items)} hosts carry {self.settings.host_label}={resource_name}: {names}")
        return items[0] if items else None

    def create_paused_host(self, resource_name: str) -> dict:
        # No BMC address and no boot MAC address: there is nothing for the operator to reach,
        # and the annotation tells it not to try.
        body = {
            "apiVersion": f"{self.settings.bmh_group}/{self.settings.bmh_version}",
            "kind": "BareMetalHost",
            "metadata": {
                "name": resource_name,
                "namespace": self.settings.namespace,
                "annotations": {PAUSED_ANNOTATION: "prognose-provisioner"},
                "labels": {self.settings.host_label: resource_name},
            },
            "spec": {"online": False},
        }
        try:
            return self.objects.create_namespaced_custom_object(body=body, **self._coordinates())
        except ApiException as failure:
            raise ClusterError(f"could not create a host for {resource_name!r}: {failure.reason}") from failure

    def patch_host(self, host_name: str, patch: dict) -> None:
        try:
            self.objects.patch_namespaced_custom_object(name=host_name, body=patch, **self._coordinates())
        except ApiException as failure:
            raise ClusterError(f"could not change host {host_name!r}: {failure.reason}") from failure

    def write_user_data(self, host_name: str, cloud_config: str) -> str:
        name = user_data_name(host_name)
        secret = client.V1Secret(
            metadata=client.V1ObjectMeta(name=name, namespace=self.settings.namespace),
            type="Opaque",
            string_data={"userData": cloud_config},
        )
        try:
            try:
                self.core.create_namespaced_secret(namespace=self.settings.namespace, body=secret)
            except ApiException as failure:
                if failure.status != 409:
                    raise
                self.core.replace_namespaced_secret(name=name, namespace=self.settings.namespace, body=secret)
        except ApiException as failure:
            raise ClusterError(f"could not write the cloud-config for {host_name!r}: {failure.reason}") from failure
        return name

    def provisioning_state(self, host_name: str) -> str | None:
        try:
            host = self.objects.get_namespaced_custom_object(name=host_name, **self._coordinates())
        except ApiException as failure:
            raise ClusterError(f"could not read host {host_name!r}: {failure.reason}") from failure
        return (host.get("status") or {}).get("provisioning", {}).get("state")
