/**
 * Writes the BareMetalHost objects the test cluster starts with.
 *
 * The provisioning receiver does not create these — it patches one that already exists,
 * looked up by the booking's resourceName. That makes the machine's name in Postgres and
 * its name in Kubernetes the same string, held in two systems, with nothing checking they
 * agree. Renaming a resource in the admin UI silently stops it provisioning.
 *
 * So the objects are generated from the very list the seed uses, and a mismatch becomes
 * impossible rather than merely unlikely.
 *
 * Usage: node tests/e2e/kubernetes/generate-hosts.mjs > hosts.generated.yaml
 */

import { SERVERS } from '../../fixtures/seed.mjs';

const NAMESPACE = process.env.K8S_NAMESPACE || 'metal3';

/** Reads the management address out of the free-text spec string, e.g. "bmc: 10.0.13.11". */
const managementAddressOf = (specs) => specs.match(/(?:^|;)\s*bmc:\s*([^;]+)/)?.[1]?.trim() || null;

const documents = [`---
apiVersion: v1
kind: Namespace
metadata:
  name: ${NAMESPACE}`];

for (const server of SERVERS) {
  const managementAddress = managementAddressOf(server.specs);

  // srv-old-12 declares no BMC, so it gets no machine here. That is deliberate: it leaves
  // the suite one resource that can be booked but never provisioned, which is exactly what
  // happens in the lab when a name is typed in for hardware Metal³ does not know about.
  if (!managementAddress) continue;

  documents.push(`---
apiVersion: v1
kind: Secret
metadata:
  name: ${server.name}-bmc
  namespace: ${NAMESPACE}
type: Opaque
stringData:
  username: irrelevant
  password: no-operator-is-running-to-use-this`);

  documents.push(`---
apiVersion: metal3.io/v1alpha1
kind: BareMetalHost
metadata:
  name: ${server.name}
  namespace: ${NAMESPACE}
  labels:
    prognose.polito.it/seeded: "true"
spec:
  online: false
  bmc:
    address: redfish-virtualmedia://${managementAddress}/redfish/v1/Systems/1
    credentialsName: ${server.name}-bmc
    disableCertificateVerification: true`);
}

process.stdout.write(`${documents.join('\n')}\n`);
