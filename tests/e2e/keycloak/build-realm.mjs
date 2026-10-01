/**
 * Writes the realm the integration stack imports.
 *
 * It is the fixture realm, tests/fixtures/keycloak/realm.json, with one thing added: the
 * address this stack serves the frontend on. Keycloak refuses to redirect anywhere it was
 * not told about, and the fixture realm only knows http://localhost:3000, which is usually
 * already taken by a dev server or the local stack in deploy/compose.
 *
 * It is derived rather than copied because the fixture realm pins the user and group IDs that
 * resources, bookings and SSH keys refer to. A separate copy that fell out of step with it
 * would produce a stack where seeded data points at users who do not exist.
 *
 * Usage: node tests/e2e/keycloak/build-realm.mjs
 */

import { readFileSync, writeFileSync, mkdirSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { dirname, join } from 'node:path';

const here = dirname(fileURLToPath(import.meta.url));
const CANONICAL_REALM = join(here, '../../fixtures/keycloak/realm.json');
const OUTPUT_DIRECTORY = join(here, 'import');

const FRONTEND_ORIGIN = process.env.FRONTEND_ORIGIN || 'http://localhost:23000';
const BROWSER_CLIENT = 'resource-management-app';

const realm = JSON.parse(readFileSync(CANONICAL_REALM, 'utf8'));

const client = realm.clients.find((candidate) => candidate.clientId === BROWSER_CLIENT);
if (!client) {
  throw new Error(`${BROWSER_CLIENT} is not in ${CANONICAL_REALM}, so the frontend could not log in`);
}

const add = (list, value) => (list.includes(value) ? list : [...list, value]);

client.redirectUris = add(client.redirectUris || [], `${FRONTEND_ORIGIN}/*`);
client.webOrigins = add(client.webOrigins || [], FRONTEND_ORIGIN);

mkdirSync(OUTPUT_DIRECTORY, { recursive: true });
writeFileSync(join(OUTPUT_DIRECTORY, 'realm.generated.json'), `${JSON.stringify(realm, null, 2)}\n`);

console.log(`  ${BROWSER_CLIENT} may now return to ${FRONTEND_ORIGIN}`);
