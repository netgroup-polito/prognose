# Metal3 provisioner

Installs a machine for the length of a booking, through a [Metal3](https://metal3.io/)
`BareMetalHost`.

| Delivery | What happens to the host |
|---|---|
| `EVENT_START` | Its image is set to the booking's, with `checksumType: auto`. A Secret `<host>-userdata` gets a cloud-config with the booker's public keys, and the host is pointed at it and powered on. |
| `EVENT_END` | The image and the cloud-config reference are cleared and the host is powered off, which Metal3 answers by deprovisioning it. |
| `EVENT_DELETED` | The same as `EVENT_END` if the booking was under way when it was cancelled; nothing otherwise. |

Deliveries for other resource types, and other events, are answered 200 and ignored.

When a start has been handled and a notification address is configured, the provisioner
watches the host until Metal3 reports it `provisioned` or failed, or until
`PROVISIONING_TIMEOUT` passes, and tells the booker which.

## Settings

| Variable | Default | |
|---|---|---|
| `WEBHOOK_SECRET` | required | The secret shared with Prognose. Deliveries are refused without a matching signature, and callbacks are signed with it. |
| `K8S_NAMESPACE` | `default` | The namespace holding the hosts. Every call stays in it. |
| `RESOURCE_TYPE` | `Server` | The resource type this provisioner acts on. |
| `HOST_SELECTION` | `name` | `name`: the host has the resource's name. `label`: the host carries `HOST_LABEL=<resource name>`. |
| `HOST_LABEL` | `prognose.io/resource` | The label used by `HOST_SELECTION=label`, and put on hosts this provisioner creates. |
| `CLOUD_INIT_USER` | `prognose` | The account the booker's keys are installed for. It has passwordless sudo. |
| `CLOUD_CONFIG_FILE` | none | A cloud-config file to start from, for example with an operators' account. The booker's user is added to its `users`. |
| `REQUIRE_PAUSED_HOSTS` | `false` | Refuse to change a host that is not annotated `baremetalhost.metal3.io/paused`. |
| `CREATE_MISSING_HOSTS` | `false` | Create a paused host, with no BMC address, when a booking names one that does not exist. Needs `REQUIRE_PAUSED_HOSTS`. |
| `DRY_RUN` | `false` | Log what would be changed and change nothing. Needs no cluster. |
| `PROVISIONING_TIMEOUT` | `600` | Seconds to wait for a host to finish provisioning before telling the booker it failed. |
| `WEBHOOK_LOG_ENDPOINT` | none | Prognose's `/api/webhooks/log`, to record what happened to each delivery. |
| `NOTIFICATION_ENDPOINT` | none | Prognose's `/api/notifications/webhook`, to tell the booker. |
| `CALLBACK_TIMEOUT` | `30` | Seconds allowed for each callback. |
| `PORT` | `8080` | |
| `LOG_LEVEL` | `INFO` | |
| `BMH_API_GROUP`, `BMH_API_VERSION`, `BMH_PLURAL` | `metal3.io`, `v1alpha1`, `baremetalhosts` | |

A setting that cannot be read stops the service.

### Testing on a cluster that runs real machines

The Metal3 operator acts on every `BareMetalHost` it watches, and by default it watches every
namespace. A test deployment should use a namespace of its own, `REQUIRE_PAUSED_HOSTS=true`
and `CREATE_MISSING_HOSTS=true`. It then only ever writes hosts that are paused and have no
BMC address, which the operator leaves alone, and it cannot touch a real machine even if one
is in that namespace.

## Permissions

A Role in `K8S_NAMESPACE`, never a ClusterRole:

| | |
|---|---|
| `baremetalhosts.metal3.io` | `get`, `list`, `patch`, and `create` with `CREATE_MISSING_HOSTS` |
| `secrets` | `create`, `update` |

## Checking a change

```bash
pip install -r requirements-dev.txt
ruff check . && pytest
```

`tests/test_contract.py` checks the payload model against
`contracts/provisioner-payload.schema.json`. `tests/e2e` in the repository root books a
machine through Prognose and reads back the host this provisioner patched.
