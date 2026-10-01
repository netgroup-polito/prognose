# Releasing

One version covers everything: the backend, the frontend, the two provisioners and the chart
are released together, because they are only ever tested together.

## Cutting a release

```bash
git tag v2.0.0
git push origin v2.0.0
```

That runs the whole of CI against the tagged commit and, only if it passes, publishes:

| | |
|---|---|
| `prognosepolito/prognose-backend:2.0.0` and `:2.0` | |
| `prognosepolito/prognose-frontend:2.0.0` and `:2.0` | |
| `prognosepolito/prognose-provisioner-metal3:2.0.0` and `:2.0` | |
| `prognosepolito/prognose-provisioner-cisco-switch-port:2.0.0` and `:2.0` | |

and nothing else: no `latest`, because a deployment following it would upgrade without
anyone deciding to.

Nothing is published from a commit whose checks failed. The publish job waits on the build,
test and end-to-end jobs and refuses if any of them failed — a job that was *skipped*, as the
build jobs are for a documentation-only change, does not block it.

## Between releases

Every push to `main` publishes `main` and `sha-<commit>` for the same four images. Those are for
pointing a test cluster at a change before it is released. Do not pin a production deployment
to either: `main` moves under you and `sha-` tags are never cleaned up.

## Before you tag

These files carry the version, and nothing checks that they agree:

| | |
|---|---|
| `deploy/chart/values.yaml` | `be.image.tag`, `fe.image.tag`, and `provisioners.*.image.tag` |
| `deploy/chart/Chart.yaml` | `appVersion`, and `version` for the chart's own |
| `frontend/package.json` | and `package-lock.json` with it, or `npm ci` fails |

Bump them in the commit you are about to tag, so the chart a release ships deploys the images
that release built.

The chart's own `version` moves independently: bump it when the templates change, not when the
application does.

## What the numbers mean

The backend was at 1.9.10 and the frontend at 1.5.15 when they lived in separate repositories
and were versioned separately. The single repository starts at **2.0.0**: the same product, and
a major bump because the backend is a different implementation, the event processor was folded
into it, and the schema is now created by migrations rather than by Hibernate.

There is no `-postgres` or `-oracle` suffix any more. The Java image was built twice, once per
JDBC driver; this service speaks to Postgres only.

## Credentials

The publish job needs two repository secrets:

| | |
|---|---|
| `DOCKER_USERNAME` | a Docker Hub account with push rights to `prognosepolito` |
| `DOCKER_PASSWORD` | an access token for it, not the account password |

The namespace `prognosepolito` is written into `.github/workflows/ci.yml` rather than taken
from the secret, so the build logs are readable — a secret would appear masked. A fork changes
that one line.
