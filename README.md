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
| `backend/` | The API, in Go. Also announces bookings that start, end or are cancelled to the provisioners. |
| `frontend/` | The web interface, React and Vite. |
| `provisioners/metal3/` | Installs a machine for a booking, through a Metal³ `BareMetalHost`. |
| `provisioners/cisco-switch-port/` | Puts a Cisco switch port on a booking's VLAN. |
| `provisioners/example/` | A worked example to copy when writing a provisioner for something else. |
| `contracts/` | The payload a provisioner has to accept. |
| `deploy/chart/` | Helm chart, including the provisioners. |
| `deploy/compose/` | The local stack. |
| `tests/e2e/` | Runs everything together and checks it, without any hardware. |
| `docs/` | How releases are made. |

## Tests

```bash
cd backend && go test ./...                         # unit
cd frontend && npm test                             # unit
cd provisioners/metal3 && pytest                    # unit, and the same for cisco-switch-port
./tests/e2e/run.sh                                  # the whole system, in Docker
```

`tests/e2e` starts every component, seeds it, drives the web interface in a real browser, and
checks that booking a machine produces the correct Kubernetes object. It needs no hardware —
`tests/e2e/README.md` explains why.

## Licence

Apache 2.0. See [LICENSE](LICENSE).
