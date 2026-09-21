import { test, expect } from '@playwright/test';
import { asUser, findByName, forgetPreviousBooking, freeMachines } from '../support/api.mjs';
import { machineEventually, userDataFor } from '../support/cluster.mjs';

/**
 * Checks that booking a machine produces the correct Kubernetes object.
 *
 * Sequence: this test creates a booking through the REST API, starting 60 seconds from now.
 * The event processor polls the events table every second, finds it, and POSTs a signed
 * payload to the provisioning receiver. The receiver patches the BareMetalHost named after
 * the booked resource, setting spec.image, spec.online and a reference to a secret holding
 * the owner's SSH keys. The test then reads that object back with kubectl.
 *
 * No component is stubbed. The Metal³ operator is not running, so nothing acts on the
 * patched object and no hardware is involved, but every step before that is real.
 */

const TEST_PUBLIC_KEY =
  'ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIJL0ZpQ2hVHbGF5b3V0IGtleSBmb3IgdGVzdHM integration@example.org';

test.describe('provisioning', () => {
  test.describe.configure({ mode: 'serial' });

  test('a booked machine is told which image to install and who may log in', async () => {
    const admin = await asUser('admin');
    const jsmith = (await admin('GET', '/users')).find((person) => person.username === 'jsmith');

    // A key, so the cloud-config the receiver writes has something to put in it. Without
    // one the receiver warns and carries on, and the assertion below would prove nothing.
    // Not wrapped in a catch: if adding a key stops working, this test should say so rather
    // than fail later somewhere less informative.
    const jsmithsClient = await asUser('jsmith');
    const existingKeys = await jsmithsClient('GET', '/users/me/ssh-keys');
    if (existingKeys.length === 0) {
      await jsmithsClient('POST', '/users/me/ssh-keys', {
        label: 'integration',
        sshPublicKey: TEST_PUBLIC_KEY
      });
    }

    await forgetPreviousBooking(admin, 'Provisioning check');
    const [resource] = await freeMachines(admin, 1);
    const image = await findByName(admin, '/iso-images/admin', 'ubuntu-24');
    const start = new Date(Date.now() + 60_000);

    await admin('POST', '/events', {
      title: 'Provisioning check',
      description: 'Provisioning check',
      start: start.toISOString(),
      end: new Date(start.getTime() + 3600_000).toISOString(),
      resourceId: resource.id,
      userId: jsmith.id,
      osSelectionType: 'STANDARD',
      selectedIsoId: image.id
    });

    // Waiting for this booking's image, not merely for "an image": a machine patched by an
    // earlier run would otherwise satisfy the wait instantly and the test would pass on
    // stale state.
    const machine = await machineEventually(resource.name, (host) => host.spec?.image?.url === image.imageUrl, {
      seconds: 90
    });

    expect(machine.spec.online, 'a booked machine has to be powered on').toBe(true);

    const cloudConfig = await userDataFor(resource.name);
    expect(cloudConfig, "the booking's owner must be able to log in").toContain(TEST_PUBLIC_KEY.split(' ')[1]);
  });

  /**
   * This test fails until the provisioning webhook is changed. See
   * provisioning-webhook-next-steps.md section 1.
   *
   * app/utils.py passes `checksum_type="sha256"` as a literal. The debian-12 image is
   * published with a SHA512SUMS file, so the BareMetalHost ends up naming a list of SHA-512
   * digests in spec.image.checksum while declaring them SHA-256, and Ironic refuses the
   * image. Nothing reports it: the webhook returned 200 and the booking is marked notified.
   *
   * The wanted value is "auto", not "sha512". Metal³ can work the algorithm out from the
   * digest itself, which removes the need for the receiver to know or for the value to be
   * correct in the iso_images row. Omitting the field entirely is not an alternative — the
   * Metal³ default is MD5.
   *
   * debian-12 is the case that shows the problem because it is the only seeded image not
   * published with SHA-256. The other three agree with the hardcoded guess by chance.
   */
  test('Metal3 is asked to work out the checksum algorithm itself', async () => {
    const admin = await asUser('admin');
    const jsmith = (await admin('GET', '/users')).find((person) => person.username === 'jsmith');

    await forgetPreviousBooking(admin, 'Checksum check');
    const [resource] = await freeMachines(admin, 1);
    const image = await findByName(admin, '/iso-images/admin', 'debian-12');
    expect(image.checksumUrl, 'the seed publishes this one with SHA-512 digests').toContain('SHA512SUMS');

    const start = new Date(Date.now() + 60_000);
    await admin('POST', '/events', {
      title: 'Checksum check',
      description: 'Checksum check',
      start: start.toISOString(),
      end: new Date(start.getTime() + 3600_000).toISOString(),
      resourceId: resource.id,
      userId: jsmith.id,
      osSelectionType: 'STANDARD',
      selectedIsoId: image.id
    });

    const machine = await machineEventually(resource.name, (host) => host.spec?.image?.url === image.imageUrl, {
      seconds: 90
    });

    expect(machine.spec.image.checksum, 'the digest file the image publishes').toBe(image.checksumUrl);
    expect(
      machine.spec.image.checksumType,
      'anything other than auto means the receiver decided the algorithm instead of Metal3'
    ).toBe('auto');
  });
});
