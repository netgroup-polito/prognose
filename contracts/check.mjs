/**
 * Compares what the senders really put on the wire against what the receiver really accepts.
 *
 * A rejected webhook produces no visible symptom. It is sent from a background thread, the
 * exception is caught and logged, and the booking is marked notified regardless — so a
 * payload the receiver rejects is indistinguishable from a machine that was provisioned
 * correctly. This check is the only thing that reports it, and it takes milliseconds.
 *
 * It reads payloads that were really sent, recorded by the reference receiver, instead of
 * constructing them from the Java DTO classes. Those classes do not match what is sent: the
 * event processor declares a BatchEventWebhookPayload that nothing constructs, carrying a
 * field name that was renamed.
 *
 * Usage: node contracts/check.mjs
 * Settings: RECORDER_URL (default http://localhost:25002)
 */

import { readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { dirname, join } from 'node:path';

const RECORDER_URL = process.env.RECORDER_URL || 'http://localhost:25002';

const here = dirname(fileURLToPath(import.meta.url));
const contract = JSON.parse(readFileSync(join(here, 'provisioner-payload.schema.json'), 'utf8'));

const declared = Object.keys(contract.properties);
const required = contract.required;

/**
 * Which sender a payload came from. The backend wraps everything it sends in "data"; the
 * event processor sends a flat object. Nothing labels them, so the shape is the only tell.
 */
const senderOf = (payload) => ('data' in payload ? 'backend' : 'event-processor');

const typeMatches = (value, allowed) => {
  const names = Array.isArray(allowed) ? allowed : [allowed];
  const actual = value === null ? 'null' : Array.isArray(value) ? 'array' : typeof value;
  return names.some((name) => (name === 'integer' ? Number.isInteger(value) : name === actual));
};

const describe = (payload) => {
  const missing = required.filter((field) => payload[field] === undefined || payload[field] === null);
  const undeclared = Object.keys(payload).filter((field) => !declared.includes(field));
  const wrongType = Object.entries(payload)
    .filter(([field, value]) => contract.properties[field] && !typeMatches(value, contract.properties[field].type))
    .map(([field]) => field);
  return { missing, undeclared, wrongType };
};

/**
 * Waits until the event processor has sent something, then returns everything recorded.
 *
 * Waiting for the event processor specifically, rather than for any delivery at all, matters.
 * The backend sends EVENT_CREATED the instant a booking is created, so during seeding its
 * payloads arrive immediately. The event processor only sends when a booking comes within
 * five minutes of starting, which can be several seconds later. A check that stopped at the
 * first delivery would analyse the backend's payloads alone and then report every field only
 * the event processor sends as one that nobody sends, which is the opposite of the truth.
 */
const recordedDeliveries = async ({ seconds = 120 } = {}) => {
  let recorded = [];
  for (let attempt = 0; attempt < seconds * 2; attempt += 1) {
    const response = await fetch(`${RECORDER_URL}/deliveries`);
    if (!response.ok) throw new Error(`the recorder at ${RECORDER_URL} answered ${response.status}`);
    recorded = (await response.json()).deliveries;
    if (recorded.some((payload) => senderOf(payload) === 'event-processor')) return recorded;
    await new Promise((resume) => setTimeout(resume, 500));
  }
  return recorded;
};

const main = async () => {
  const deliveries = await recordedDeliveries();

  if (deliveries.length === 0) {
    console.error('Nothing was recorded, so nothing was checked.');
    console.error('Either no booking reached its start time, or nothing is sending webhooks at all.');
    process.exitCode = 1;
    return;
  }

  const senders = new Set(deliveries.map(senderOf));
  if (!senders.has('event-processor')) {
    console.error('The event processor sent nothing, so the payloads that provision machines');
    console.error('were not checked. Every field only it sends would be reported below as one');
    console.error('nobody sends, which would be wrong, so this is a failure rather than a note.');
    process.exitCode = 1;
    return;
  }

  // One payload per kind of thing sent. Twenty EVENT_STARTs have the same shape, and the
  // report should say that once.
  const examples = new Map();
  for (const payload of deliveries) {
    const kind = `${senderOf(payload)} ${payload.eventType}`;
    if (!examples.has(kind)) examples.set(kind, payload);
  }

  console.log(`${deliveries.length} deliveries recorded, ${examples.size} distinct kinds\n`);

  const neverSent = new Set(declared);
  let refused = 0;

  for (const [kind, payload] of [...examples].sort()) {
    // The Java backend also sends {eventType, timestamp, webhookId, data} when something is
    // created or changed. That is a notification, not an instruction to provision, and it is
    // not what this contract describes; the Go backend does not send it at all.
    if (senderOf(payload) === 'backend') {
      console.log(`not checked  ${kind}: a notification wrapped in data, not a provisioning delivery`);
      continue;
    }
    Object.keys(payload).forEach((field) => neverSent.delete(field));
    const { missing, undeclared, wrongType } = describe(payload);
    const accepted = missing.length === 0 && wrongType.length === 0;
    if (!accepted) refused += 1;

    console.log(`${accepted ? 'accepted' : 'REFUSED '}  ${kind}`);
    if (missing.length) console.log(`            missing required: ${missing.join(', ')}`);
    if (wrongType.length) console.log(`            wrong type: ${wrongType.join(', ')}`);
    if (undeclared.length) console.log(`            sent but not accepted, so silently dropped: ${undeclared.join(', ')}`);
  }

  if (neverSent.size > 0) {
    console.log(`\naccepted but never sent by anybody: ${[...neverSent].sort().join(', ')}`);
    console.log('  the receiver will see these as absent, whatever it defaults them to');
  }

  if (refused > 0) {
    console.log(`\n${refused} of ${examples.size} kinds of delivery would be refused with 422`);
    process.exitCode = 1;
  }
};

main().catch((error) => {
  console.error(error.message);
  process.exitCode = 1;
});
