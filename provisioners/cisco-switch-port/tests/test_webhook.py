import json
from datetime import UTC, datetime, timedelta

import pytest
from fastapi.testclient import TestClient

from provisioner import commands, signatures
from provisioner.app import create_app
from provisioner.settings import Settings, SettingsError
from provisioner.switch import SwitchError, interfaces_in

SECRET = "test-secret"


class FakeSwitch:
    def __init__(self, on_vlan=None, broken=False):
        self.sent = []
        self.on_vlan = on_vlan or {}
        self.broken = broken

    def interfaces_on_vlan(self, vlan):
        return self.on_vlan.get(vlan, [])

    def run(self, sent):
        if self.broken:
            raise SwitchError("the switch did not answer")
        self.sent.append(sent)


class RecordingCallbacks:
    configured = True

    def __init__(self):
        self.reports = []
        self.notifications = []

    def report(self, webhook_id, event_type, succeeded, payload, response, status_code=None, resource_id=None):
        self.reports.append((event_type, succeeded))

    def notify(self, webhook_id, user_id, message, kind):
        self.notifications.append((kind, message))


def settings(**changes):
    environment = {"WEBHOOK_SECRET": SECRET, "SWITCH_HOST": "switch.example", "SWITCH_USERNAME": "prognose",
                   "SWITCH_PASSWORD": "secret", "DEFAULT_VLAN_ID": "10", "RESOURCE_TYPE": "Switch port"}
    environment.update(changes)
    return Settings.from_environment(environment)


def delivery(event_type="EVENT_START", **changes):
    now = datetime.now(UTC)
    body = {
        "eventType": event_type,
        "timestamp": now.isoformat(),
        "eventId": "42",
        "webhookId": 5,
        "userId": "someone",
        "username": "some.one",
        "eventStart": (now + timedelta(minutes=5)).isoformat(),
        "eventEnd": (now + timedelta(hours=1)).isoformat(),
        "customParameters": json.dumps({"vlan_id": "987"}),
        "resourceId": 9,
        "resourceName": "Hu1/0/1",
        "resourceType": "Switch port",
    }
    body.update(changes)
    return json.dumps(body).encode()


def post(client, body, secret=SECRET):
    return client.post("/webhook", content=body, headers={signatures.HEADER: signatures.sign(body, secret)})


def service(switch, **changes):
    callbacks = RecordingCallbacks()
    return TestClient(create_app(settings(**changes), switch, callbacks)), callbacks


def test_a_start_puts_the_port_on_the_booked_vlan():
    switch = FakeSwitch()
    client, callbacks = service(switch)

    answer = post(client, delivery())

    assert answer.status_code == 200, answer.text
    assert switch.sent == [[
        "vlan 987", "name prognose-some.one-987", "exit",
        "interface Hu1/0/1", "switchport mode access", "switchport access vlan 987", "no shutdown", "exit",
    ]]
    assert callbacks.reports == [("EVENT_START", True)]
    assert callbacks.notifications[-1][0] == "SUCCESS"


def test_an_end_puts_the_port_back_on_the_default_vlan():
    switch = FakeSwitch()
    client, _ = service(switch)

    post(client, delivery("EVENT_END"))

    assert switch.sent == [[
        "interface Hu1/0/1", "switchport mode access", "switchport access vlan 10", "no shutdown", "exit",
    ]]


def test_cancelling_a_booking_under_way_puts_the_port_back():
    now = datetime.now(UTC)
    switch = FakeSwitch()
    client, _ = service(switch)

    post(client, delivery("EVENT_DELETED", eventStart=(now - timedelta(minutes=5)).isoformat()))

    assert switch.sent and "switchport access vlan 10" in switch.sent[0]


def test_cancelling_a_booking_not_yet_started_touches_nothing():
    switch = FakeSwitch()
    client, _ = service(switch)

    assert post(client, delivery("EVENT_DELETED")).json()["status"] == "ignored"
    assert switch.sent == []


@pytest.mark.parametrize("vlan", ["10\nno ip routing", "abc", "0", "4095", "-5", True, None])
def test_a_vlan_that_is_not_a_plain_number_in_range_is_refused(vlan):
    switch = FakeSwitch()
    client, _ = service(switch)

    answer = post(client, delivery(customParameters=json.dumps({"vlan_id": vlan})))

    assert answer.status_code == 422 and switch.sent == []


@pytest.mark.parametrize("name", ["Hu1/0/1\nreload", "Hu1/0/1 ; reload", "", "port one"])
def test_a_resource_name_that_is_not_an_interface_is_refused(name):
    switch = FakeSwitch()
    client, _ = service(switch)

    assert post(client, delivery(resourceName=name)).status_code == 422
    assert switch.sent == []


def test_a_username_cannot_change_the_vlan_name_command():
    assert commands.vlan_name("prognose", "a b\nreload", 7) == "prognose-a-b-reload-7"


def test_a_vlan_already_in_use_elsewhere_is_reported_to_the_booker():
    switch = FakeSwitch(on_vlan={987: ["Hu1/0/2"]})
    client, callbacks = service(switch)

    post(client, delivery())

    assert callbacks.notifications[0][0] == "WARNING" and "Hu1/0/2" in callbacks.notifications[0][1]
    assert switch.sent


def test_a_switch_that_fails_is_reported():
    client, callbacks = service(FakeSwitch(broken=True))

    answer = post(client, delivery())

    assert answer.status_code == 502
    assert callbacks.reports == [("EVENT_START", False)]
    assert callbacks.notifications[-1][0] == "ERROR"


def test_another_resource_type_is_ignored():
    switch = FakeSwitch()
    client, _ = service(switch)

    assert post(client, delivery(resourceType="Server")).json()["status"] == "ignored"
    assert switch.sent == []


def test_a_wrong_signature_is_refused():
    switch = FakeSwitch()
    client, _ = service(switch)

    assert post(client, delivery(), secret="wrong").status_code == 401
    assert switch.sent == []


def test_a_dry_run_needs_no_switch_credentials():
    configured = Settings.from_environment({"WEBHOOK_SECRET": SECRET, "DRY_RUN": "true"})
    assert configured.dry_run and configured.switch_host is None


def test_without_a_dry_run_the_switch_is_required():
    with pytest.raises(SettingsError):
        Settings.from_environment({"WEBHOOK_SECRET": SECRET})


def test_the_ports_on_a_vlan_are_read_from_the_ports_column():
    shown = (
        "\n"
        "VLAN Name                             Status    Ports\n"
        "---- -------------------------------- --------- -------------------------------\n"
        "987  gi-lab-987                       active    Hu1/0/1, Hu1/0/2, Gi1/0/3\n"
        "                                                Gi1/0/4\n"
        "\n"
        "VLAN Type  SAID       MTU   Parent RingNo BridgeNo Stp  BrdgMode Trans1 Trans2\n"
        "---- ----- ---------- ----- ------ ------ -------- ---- -------- ------ ------\n"
        "987  enet  100987     1500  -      -      -        -    -        0      0\n"
    )

    assert interfaces_in(shown, 987) == ["Hu1/0/1", "Hu1/0/2", "Gi1/0/3", "Gi1/0/4"]


def test_a_vlan_that_does_not_exist_has_no_ports():
    assert interfaces_in("VLAN id 12 not found in current VLAN database", 12) == []
