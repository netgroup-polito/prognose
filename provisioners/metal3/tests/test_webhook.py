import json
from datetime import UTC, datetime, timedelta

import pytest
from fastapi.testclient import TestClient

from provisioner import signatures
from provisioner.actions import Provisioner
from provisioner.app import create_app
from provisioner.hosts import PAUSED_ANNOTATION
from provisioner.settings import Settings, SettingsError

SECRET = "test-secret"


class FakeCluster:
    def __init__(self, hosts=None):
        self.hosts = {name: host for name, host in (hosts or {}).items()}
        self.patches = []
        self.user_data = {}
        self.created = []

    def find_host(self, resource_name):
        return self.hosts.get(resource_name)

    def create_paused_host(self, resource_name):
        host = {"metadata": {"name": resource_name, "annotations": {PAUSED_ANNOTATION: "prognose-provisioner"}}}
        self.hosts[resource_name] = host
        self.created.append(resource_name)
        return host

    def patch_host(self, host_name, patch):
        self.patches.append((host_name, patch))

    def write_user_data(self, host_name, cloud_config):
        self.user_data[host_name] = cloud_config
        return f"{host_name}-userdata"

    def provisioning_state(self, host_name):
        return "provisioned"


class RecordingCallbacks:
    def __init__(self, configured=False):
        self.reports = []
        self.notifications = []
        self.configured = configured

    def report(self, webhook_id, event_type, succeeded, payload, response, status_code=None, resource_id=None):
        self.reports.append((event_type, succeeded, response))

    def notify(self, webhook_id, user_id, message, kind):
        self.notifications.append((user_id, kind, message))


def host(name, paused=False):
    annotations = {PAUSED_ANNOTATION: ""} if paused else {}
    return {"metadata": {"name": name, "annotations": annotations}}


def settings(**changes):
    environment = {"WEBHOOK_SECRET": SECRET, "K8S_NAMESPACE": "hosts"}
    environment.update(changes)
    return Settings.from_environment(environment)


def delivery(event_type="EVENT_START", **changes):
    now = datetime.now(UTC)
    body = {
        "eventType": event_type,
        "timestamp": now.isoformat(),
        "eventId": "42",
        "webhookId": 3,
        "userId": "someone",
        "username": "someone",
        "sshKeys": ["ssh-ed25519 AAAAexample someone@example.org"],
        "operatingSystem": "Debian 12",
        "imageUrl": "https://images.example.org/debian-12.qcow2",
        "checksumUrl": "https://images.example.org/SHA512SUMS",
        "checksumType": "sha512",
        "eventStart": (now + timedelta(minutes=5)).isoformat(),
        "eventEnd": (now + timedelta(hours=1)).isoformat(),
        "resourceId": 7,
        "resourceName": "srv-01",
        "resourceType": "Server",
        "siteId": "lab",
    }
    body.update(changes)
    return json.dumps(body).encode()


def post(client, body, secret=SECRET):
    return client.post("/webhook", content=body,
                       headers={signatures.HEADER: signatures.sign(body, secret), "Content-Type": "application/json"})


def service(cluster, callbacks=None, **changes):
    callbacks = callbacks or RecordingCallbacks()
    configured = settings(**changes)
    provisioner = Provisioner(configured, cluster, callbacks, start_monitor=lambda work: work())
    return TestClient(create_app(configured, cluster, callbacks, provisioner)), callbacks


def test_a_start_provisions_the_host_with_the_bookers_keys():
    cluster = FakeCluster({"srv-01": host("srv-01")})
    client, callbacks = service(cluster)

    answer = post(client, delivery())

    assert answer.status_code == 200, answer.text
    [(name, patch)] = cluster.patches
    assert name == "srv-01"
    assert patch["spec"]["online"] is True
    assert patch["spec"]["image"] == {
        "url": "https://images.example.org/debian-12.qcow2",
        "checksum": "https://images.example.org/SHA512SUMS",
        "checksumType": "auto",
        "format": "qcow2",
    }
    assert patch["spec"]["userData"] == {"name": "srv-01-userdata", "namespace": "hosts"}
    assert "ssh-ed25519 AAAAexample" in cluster.user_data["srv-01"]
    assert callbacks.reports == [("EVENT_START", True, "provisioning of srv-01 has started")]


def test_the_checksum_algorithm_is_left_to_metal3_whatever_the_booking_says():
    cluster = FakeCluster({"srv-01": host("srv-01")})
    client, _ = service(cluster)

    post(client, delivery(checksumType="sha256"))

    assert cluster.patches[0][1]["spec"]["image"]["checksumType"] == "auto"


def test_the_cloud_config_adds_the_configured_user_to_any_extra_configuration(tmp_path):
    extra = tmp_path / "cloud-config.yaml"
    extra.write_text("ssh_pwauth: false\nusers:\n  - name: operator\n    lock_passwd: true\n")
    cluster = FakeCluster({"srv-01": host("srv-01")})
    client, _ = service(cluster, CLOUD_CONFIG_FILE=str(extra), CLOUD_INIT_USER="lab")

    post(client, delivery())

    written = cluster.user_data["srv-01"]
    assert written.startswith("#cloud-config\n")
    assert "name: operator" in written and "name: lab" in written and "ssh_pwauth: false" in written


def test_an_end_releases_the_host():
    cluster = FakeCluster({"srv-01": host("srv-01")})
    client, _ = service(cluster)

    answer = post(client, delivery("EVENT_END"))

    assert answer.status_code == 200
    assert cluster.patches == [("srv-01", {"spec": {"online": False, "image": None, "userData": None}})]


def test_cancelling_a_booking_under_way_releases_the_host():
    now = datetime.now(UTC)
    cluster = FakeCluster({"srv-01": host("srv-01")})
    client, _ = service(cluster)

    post(client, delivery("EVENT_DELETED", eventStart=(now - timedelta(minutes=5)).isoformat()))

    assert len(cluster.patches) == 1 and cluster.patches[0][1]["spec"]["online"] is False


def test_cancelling_a_booking_not_yet_started_touches_nothing():
    cluster = FakeCluster({"srv-01": host("srv-01")})
    client, _ = service(cluster)

    answer = post(client, delivery("EVENT_DELETED"))

    assert answer.status_code == 200 and answer.json()["status"] == "ignored"
    assert cluster.patches == []


def test_another_resource_type_is_ignored():
    cluster = FakeCluster({"srv-01": host("srv-01")})
    client, _ = service(cluster)

    answer = post(client, delivery(resourceType="Switch port"))

    assert answer.json()["status"] == "ignored" and cluster.patches == []


def test_a_wrong_signature_is_refused_before_anything_happens():
    cluster = FakeCluster({"srv-01": host("srv-01")})
    client, _ = service(cluster)

    answer = post(client, delivery(), secret="wrong")

    assert answer.status_code == 401 and cluster.patches == []


def test_something_that_is_not_a_delivery_is_refused():
    client, _ = service(FakeCluster())
    body = json.dumps({"eventType": "EVENT_START"}).encode()

    assert post(client, body).status_code == 422


def test_a_missing_host_is_reported():
    client, callbacks = service(FakeCluster())

    answer = post(client, delivery())

    assert answer.status_code == 404
    assert callbacks.reports[0][:2] == ("EVENT_START", False)


def test_with_paused_hosts_required_a_live_host_is_never_touched():
    cluster = FakeCluster({"srv-01": host("srv-01", paused=False)})
    client, _ = service(cluster, REQUIRE_PAUSED_HOSTS="true")

    answer = post(client, delivery())

    assert answer.status_code == 409
    assert cluster.patches == [] and cluster.user_data == {}


def test_a_missing_host_can_be_created_paused():
    cluster = FakeCluster()
    client, _ = service(cluster, REQUIRE_PAUSED_HOSTS="true", CREATE_MISSING_HOSTS="true")

    answer = post(client, delivery())

    assert answer.status_code == 200
    assert cluster.created == ["srv-01"]
    assert cluster.patches[0][0] == "srv-01"


def test_creating_hosts_without_requiring_them_paused_is_refused_at_startup():
    with pytest.raises(SettingsError):
        settings(CREATE_MISSING_HOSTS="true")


def test_a_dry_run_changes_nothing_and_needs_no_cluster():
    client, _ = service(None, DRY_RUN="true")

    assert post(client, delivery()).status_code == 200
    assert post(client, delivery("EVENT_END")).status_code == 200


def test_an_image_without_a_checksum_address_is_refused():
    cluster = FakeCluster({"srv-01": host("srv-01")})
    client, _ = service(cluster)

    assert post(client, delivery(checksumUrl=None)).status_code == 422
    assert cluster.patches == []


def test_an_iso_is_refused_rather_than_booted_live():
    cluster = FakeCluster({"srv-01": host("srv-01")})
    client, _ = service(cluster)

    answer = post(client, delivery(imageUrl="https://images.example.org/installer.iso"))

    assert answer.status_code == 422 and cluster.patches == []


def test_the_booker_is_told_when_the_machine_is_ready():
    cluster = FakeCluster({"srv-01": host("srv-01")})
    client, callbacks = service(cluster, RecordingCallbacks(configured=True))

    post(client, delivery())

    [(user, kind, message)] = callbacks.notifications
    assert user == "someone" and kind == "SUCCESS" and "prognose" in message


@pytest.mark.parametrize("name,value", [
    ("DRY_RUN", "maybe"), ("PORT", "eighty"), ("HOST_SELECTION", "annotation"),
])
def test_an_unreadable_setting_stops_the_service(name, value):
    with pytest.raises(SettingsError):
        settings(**{name: value})


def test_the_secret_is_required():
    with pytest.raises(SettingsError):
        Settings.from_environment({})


def test_a_signature_outside_ascii_is_refused_rather_than_failing():
    client, _ = service(FakeCluster({"srv-01": host("srv-01")}))

    answer = client.post("/webhook", content=delivery(), headers={signatures.HEADER: "é".encode("latin-1")})

    assert answer.status_code == 401
