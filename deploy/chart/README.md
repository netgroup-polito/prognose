# Prognose Helm chart

Deploys the Prognose backend and frontend, and optionally a Postgres database, a Keycloak,
the provisioners in `provisioners/`, and a network policy around all of them.

```bash
helm install prognose deploy/chart -n prognose --create-namespace -f my-values.yaml
```

Every setting, with what it does, is in [`values.yaml`](values.yaml). The defaults deploy the
backend, the frontend and a Postgres with a volume, and expect an existing Keycloak. They set
no ingress class and no certificate issuer; set both for your cluster.

## What has to be set

| | |
|---|---|
| `be.secrets.keycloakClientSecret` | The secret of the backend's service-account client. It needs the realm-management roles to read users and groups, and to change them if people and sites are to be managed from Prognose. |
| `be.config.keycloakAuthServerUrl`, `keycloakRealm`, `keycloakClientId` | |
| `postgresql.auth.password` | With the bundled Postgres. Otherwise `postgresql.enabled: false`, `be.config.dbUrl`, `be.secrets.dbUser` and `be.secrets.dbPassword`. |
| `be.ingress.host`, `fe.ingress.host` | |

The backend creates its tables on first start (`backend/migrations`). Against a database
whose user may not create tables, set `be.config.runMigrations: false` and apply the
migrations yourself.

## Shapes this chart is used in

**Self-contained**, for a demo: `keycloak.enabled` with a realm imported from a ConfigMap,
`postgresql.extraDatabases: [keycloak]`, and Keycloak served on the frontend's host through
`fe.ingress.extraPaths`. The backend can reach that Keycloak by service name while the
browser uses the public address: set `be.config.keycloakAuthServerUrl` to
`http://<release>-keycloak-service:8080/auth` and `fe.config.keycloakUrl` to the public one.
The backend only checks a token's signature, not which address it was issued for.

**With provisioners**: `provisioners.metal3.enabled` and `provisioners.ciscoSwitchPort.enabled`
deploy them. The webhooks that send them bookings are then either stored in the database and
managed from the administration page, as usual, or listed in `be.staticProvisioners`, which
fixes them for the deployment. The Metal3 provisioner gets a Role in
`provisioners.metal3.hostNamespace` and nowhere else.

**A second deployment reading another's database**, to try a new version against real data:
`be.config.eventProcessorMode: observe` with `be.staticProvisioners`, `runMigrations: false`,
and a database user that may not update `events.start_notified_at` or
`events.end_notified_at`, or delete from `events`. In observe mode the backend announces
bookings to its own provisioners without marking them announced or removing cancelled ones,
so the deployment that owns the database still does all of that itself. If both provisioners
act on a cluster with real machines, give the Metal3 one `requirePausedHosts` and
`createMissingHosts` in a namespace of its own.

## Network policy

`networkPolicy.enabled` refuses all traffic to and from the release's pods except: between
its own pods; from the namespaces in `networkPolicy.ingressControllerNamespaces`, to the
frontend, the backend and Keycloak; DNS in `networkPolicy.dnsNamespace`; and addresses outside
`networkPolicy.privateRanges`, such as a Keycloak or a provisioner reached by a public address.
Anything more, such as the Kubernetes API for the Metal3 provisioner, goes in
`networkPolicy.extraEgress`.

## Checking a change

```bash
helm lint deploy/chart --set be.secrets.keycloakClientSecret=x --set postgresql.auth.password=x
helm template prognose deploy/chart -f my-values.yaml
```
