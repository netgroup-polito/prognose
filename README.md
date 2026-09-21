# Prognose

Books physical machines in a research lab, and provisions them.

A user reserves a server for a period and chooses an operating system image. When the
reservation starts, the machine is installed with that image and the user's SSH keys, and it is
released when the reservation ends. Administrators manage machines, images and who may use
them, grouped into sites.

The hardware itself is driven by [Metal³](https://metal3.io/): this system's last action is to
write a `BareMetalHost` object into Kubernetes, and Metal³ and Ironic take it from there.

## Running it

```bash
docker compose -f deploy/compose/compose.yaml up -d
```

Then open http://localhost:3000. Three users, all with password `password`:

| | |
|---|---|
| `admin` | administers everything |
| `gverdi` | administers the `polito` site only |
| `jsmith` | books machines |

`tests/fixtures/seed.mjs` fills a fresh stack with machines, images and bookings.

## What is here

| | |
|---|---|
| `backend/` | The API, in Go. Also runs the scheduled work that provisions machines. |
| `frontend/` | The web interface, React and Vite. |
| `contracts/` | The webhook payload a provisioning receiver has to accept. |
| `examples/webhook-receiver/` | A worked example to copy when writing a receiver. |
| `deploy/chart/` | Helm chart. |
| `deploy/compose/` | The local stack. |
| `tests/e2e/` | Runs everything together and checks it, without any hardware. |
| `docs/` | Design notes and recorded behaviour. |

## Tests

```bash
cd backend && go test ./...      # unit
cd frontend && npm test          # unit
./tests/e2e/run.sh               # the whole system, in Docker
```

`tests/e2e` starts every component, seeds it, drives the web interface in a real browser, and
checks that booking a machine produces the correct Kubernetes object. It needs no hardware —
`tests/e2e/README.md` explains why.

## Contributing

See [CONTRIBUTING.md](CONTRIBUTING.md). Security reports: [SECURITY.md](SECURITY.md).

## Licence

Apache 2.0. See [LICENSE](LICENSE).
