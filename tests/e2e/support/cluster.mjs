/**
 * Reads BareMetalHost objects out of the test cluster.
 *
 * These are the objects the provisioning receiver patches, and the same ones Metal³ reads in
 * the lab before contacting a machine's BMC. The Metal³ operator is not running here, so a
 * patched object stays unchanged and can be read back.
 *
 * Reads run kubectl inside the cluster container instead of calling the Kubernetes API
 * directly. That avoids publishing port 6443 and trusting the cluster's certificate.
 */

import { execFile } from 'node:child_process';
import { promisify } from 'node:util';
import { fileURLToPath } from 'node:url';
import { dirname, join } from 'node:path';

const run = promisify(execFile);

const here = dirname(fileURLToPath(import.meta.url));
const COMPOSE_FILE = join(here, '../compose.yaml');
const NAMESPACE = 'metal3';

const kubectl = async (...argumentList) => {
  const { stdout } = await run('docker', [
    'compose', '-f', COMPOSE_FILE, 'exec', '-T',
    '-e', 'KUBECONFIG=/output/kubeconfig-internal.yaml',
    'kubernetes', 'kubectl', '-n', NAMESPACE, ...argumentList
  ], { maxBuffer: 16 * 1024 * 1024 });
  return stdout;
};

/** Returns one machine as the cluster currently holds it. */
export const machineNamed = async (name) => JSON.parse(await kubectl('get', 'baremetalhost', name, '-o', 'json'));

/** Returns the cloud-config secret the receiver writes a booking's SSH keys into. */
export const userDataFor = async (machineName) => {
  const secret = JSON.parse(await kubectl('get', 'secret', `${machineName}-userdata`, '-o', 'json'));
  const [onlyValue] = Object.values(secret.data || {});
  return onlyValue ? Buffer.from(onlyValue, 'base64').toString('utf8') : '';
};

/**
 * Polls a machine until the predicate returns true, then returns it. On timeout it reports
 * the last state it saw. Every step between a booking and this object is asynchronous — the
 * event processor polls on a timer, the webhook is sent in a background thread — so the
 * object does not exist immediately after the booking is created.
 */
export const machineEventually = async (name, isReady, { seconds = 60 } = {}) => {
  let lastSeen = null;
  for (let attempt = 0; attempt < seconds * 2; attempt += 1) {
    try {
      lastSeen = await machineNamed(name);
      if (isReady(lastSeen)) return lastSeen;
    } catch {
      // The object may not exist yet, which is only a failure once the time runs out.
    }
    await new Promise((resume) => setTimeout(resume, 500));
  }
  throw new Error(
    `${name} never reached the expected state within ${seconds}s.\n` +
    `last seen: ${JSON.stringify(lastSeen?.spec ?? null, null, 2)}`
  );
};
