# Cisco switch port provisioner

Puts a port of a Cisco switch on a VLAN for the length of a booking. It connects over SSH
with [Netmiko](https://github.com/ktbyers/netmiko) and sends Cisco IOS commands, so it works
with switches that accept them. One instance drives one switch. For another vendor, write a
sibling provisioner starting from `provisioners/example`.

A resource is a port: its name is the interface name, such as `GigabitEthernet1/0/1` or
`Hu1/0/24`, and the VLAN comes from the booking's custom parameters, as `{"vlan_id": 987}`.

| Delivery | What happens to the port |
|---|---|
| `EVENT_START` | The VLAN is created if need be, named `<prefix>-<username>-<vlan>`, and the port is put on it in access mode. If other ports are already on that VLAN, the booker is told. |
| `EVENT_END` | The port goes back on `DEFAULT_VLAN_ID`. |
| `EVENT_DELETED` | The same as `EVENT_END` if the booking was under way when it was cancelled; nothing otherwise. |

Every value that reaches a command is checked first: the VLAN must be a number from 1 to
4094, and the interface must look like an interface name. Anything else is refused with 422
and nothing is sent to the switch.

## Settings

| Variable | Default | |
|---|---|---|
| `WEBHOOK_SECRET` | required | The secret shared with Prognose. |
| `SWITCH_HOST`, `SWITCH_USERNAME`, `SWITCH_PASSWORD` | required unless `DRY_RUN` | |
| `SWITCH_DEVICE_TYPE` | `cisco_ios` | The Netmiko device type. |
| `SWITCH_PORT` | `22` | |
| `SWITCH_TIMEOUT` | `30` | Seconds. |
| `DEFAULT_VLAN_ID` | `100` | Where a port goes when its booking ends. |
| `VLAN_NAME_PREFIX` | `prognose` | |
| `RESOURCE_TYPE` | `Switch Port` | The resource type this provisioner acts on. |
| `DRY_RUN` | `false` | Log the commands it would send and open no connection. |
| `WEBHOOK_LOG_ENDPOINT` | none | Prognose's `/api/webhooks/log`. |
| `NOTIFICATION_ENDPOINT` | none | Prognose's `/api/notifications/webhook`. |
| `CALLBACK_TIMEOUT` | `30` | Seconds. |
| `PORT` | `8080` | |
| `LOG_LEVEL` | `INFO` | |

A setting that cannot be read stops the service.

## Checking a change

```bash
pip install -r requirements-dev.txt
ruff check . && pytest
```
