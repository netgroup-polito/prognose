/**
 * Fills a freshly started local stack with realistic resources and bookings.
 *
 * It only uses the public REST API, logged in through Keycloak like the frontend, so it
 * stops with a clear error as soon as the API changes shape. Running it again creates
 * nothing new: anything whose name (or booking title on the same resource) already
 * exists is left alone.
 *
 * Usage: node tests/fixtures/seed.mjs
 * Settings: KEYCLOAK_URL (default http://localhost:8180), API_URL (default http://localhost:8080/api),
 * ADMIN_PASSWORD (default password, the one the local realm import sets),
 * SEED_NOW (default now, an ISO instant every other time is measured from)
 */

import { pathToFileURL } from 'node:url';

const KEYCLOAK_URL = process.env.KEYCLOAK_URL || 'http://localhost:8180';
const API_URL = process.env.API_URL || 'http://localhost:8080/api';
const REALM = 'resource-management';
const CLIENT_ID = 'resource-management-app';
const SITE_NAME = 'polito';
const ADMIN = { username: 'admin', password: process.env.ADMIN_PASSWORD || 'password' };

const MILLISECONDS_PER_HOUR = 60 * 60 * 1000;
const MILLISECONDS_PER_DAY = 24 * MILLISECONDS_PER_HOUR;
const IMAGE_ATTEMPTS = 3;
const IMAGE_RETRY_DELAY_MILLISECONDS = 5000;

/**
 * Every time in the seed is derived from this one instant, so a run that fails can be
 * repeated exactly by passing back the value it printed. The default is the current time
 * rather than a fixed date, because bookings have to sit around "now" to mean anything —
 * determinism here buys a reproducible failure, not a frozen calendar.
 */
const runClock = process.env.SEED_NOW ? new Date(process.env.SEED_NOW) : new Date();
if (Number.isNaN(runClock.getTime())) {
  throw new Error(`SEED_NOW is not a date I can read: ${process.env.SEED_NOW}`);
}

const startOfToday = new Date(runClock);
startOfToday.setHours(0, 0, 0, 0);

const dayAt = (dayOffset, hourOfDay) =>
  new Date(startOfToday.getTime() + dayOffset * MILLISECONDS_PER_DAY + hourOfDay * MILLISECONDS_PER_HOUR).toISOString();

const minutesFromNow = (minuteOffset) => new Date(runClock.getTime() + minuteOffset * 60 * 1000).toISOString();

const RESOURCE_TYPES = [
  { name: 'Server', color: '#1976d2', customParameters: null },
  { name: 'GPU', color: '#43A047', customParameters: null },
  { name: 'Switch', color: '#FB8C00', customParameters: null },
  { name: 'Switch port', color: '#8E24AA', customParameters: JSON.stringify([{ label: 'vlan_id', required: true }]) },
  { name: 'Storage', color: '#D81B60', customParameters: null }
];

/**
 * The machines this lab has. Exported because the provisioning receiver patches a
 * BareMetalHost *by name*, so every name here must also exist in Kubernetes — see
 * kubernetes/generate-hosts.mjs, which builds those objects from this same list so the
 * two cannot drift apart.
 */
export const SERVERS = [
  { name: 'srv-gpu-01', location: 'Rack A1', specs: 'cpu: 2 x AMD EPYC 7763; ram: 512 GB; gpu: 2 x NVIDIA A100 80GB; net: 2 x Mellanox CX-6 100GbE; disk: 2 x 3.84 TB NVMe; ip: 10.0.12.11; bmc: 10.0.13.11' },
  { name: 'srv-gpu-02', location: 'Rack A1', specs: 'cpu: 2 x AMD EPYC 7763; ram: 512 GB; gpu: 2 x NVIDIA A100 80GB; net: 2 x Mellanox CX-6 100GbE; disk: 2 x 3.84 TB NVMe; ip: 10.0.12.12; bmc: 10.0.13.12' },
  { name: 'srv-gpu-03', location: 'Rack A2', specs: 'cpu: 2 x Intel Xeon Platinum 8480+; ram: 1 TB; gpu: 4 x NVIDIA H100 80GB; net: 2 x NVIDIA ConnectX-7 400GbE InfiniBand; net: 1 x Intel X710 10GbE; disk: 4 x 7.68 TB NVMe; ip: 10.0.12.13; bmc: 10.0.13.13' },
  { name: 'srv-cpu-04', location: 'Rack A2', specs: 'cpu: 2 x AMD EPYC 9654; ram: 768 GB; net: 2 x Intel E810 25GbE; disk: 2 x 1.92 TB NVMe; ip: 10.0.12.14; bmc: 10.0.13.14' },
  { name: 'srv-cpu-05', location: 'Rack A2', specs: 'cpu: 2 x AMD EPYC 9654; ram: 768 GB; net: 2 x Intel E810 25GbE; disk: 2 x 1.92 TB NVMe; ip: 10.0.12.15; bmc: 10.0.13.15' },
  { name: 'srv-cpu-06', location: 'Rack B1', specs: 'cpu: 2 x Intel Xeon Gold 6338; ram: 256 GB; net: 4 x Intel X710 10GbE; disk: 2 x 960 GB SSD; ip: 10.0.12.16; bmc: 10.0.13.16' },
  { name: 'srv-cpu-07', location: 'Rack B1', specs: 'cpu: 2 x Intel Xeon Gold 6338; ram: 256 GB; net: 4 x Intel X710 10GbE; disk: 2 x 960 GB SSD; ip: 10.0.12.17; bmc: 10.0.13.17' },
  { name: 'srv-net-08', location: 'Rack B2', specs: 'cpu: 2 x AMD EPYC 7443; ram: 256 GB; net: 2 x Mellanox CX-5 100GbE; net: 2 x Intel E810-CQDA2 100GbE; net: 1 x Broadcom BCM5720 1GbE; disk: 1 x 1.92 TB NVMe; ip: 10.0.12.18; bmc: 10.0.13.18' },
  { name: 'srv-net-09', location: 'Rack B2', specs: 'cpu: 2 x AMD EPYC 7443; ram: 256 GB; net: 4 x Mellanox CX-5 100GbE; disk: 1 x 1.92 TB NVMe; disk: 4 x 18 TB SAS HDD; ip: 10.0.12.19; ip: 192.168.50.19; bmc: 10.0.13.19' },
  { name: 'srv-arm-10', location: 'Rack B3', specs: 'cpu: 1 x Ampere Altra Q80-30; ram: 512 GB; net: 2 x Intel E810 25GbE; disk: 2 x 3.84 TB NVMe; ip: 10.0.12.20; bmc: 10.0.13.20' },
  { name: 'srv-fpga-11', location: 'Rack B3', specs: 'cpu: 2 x Intel Xeon Silver 4314; ram: 128 GB; net: 2 x Intel X710 10GbE; disk: 1 x 960 GB SSD; ip: 10.0.12.21; bmc: 10.0.13.21' },
  { name: 'srv-old-12', location: 'Rack C1', specs: '16GB RAM, 4 CPUs, 1TB SSD' }
];

const ATTACHED_DEVICES = [
  { name: 'A100 #1', parentName: 'srv-gpu-01', specs: 'gpu: NVIDIA A100 80GB; net: NVLink' },
  { name: 'A100 #2', parentName: 'srv-gpu-01', specs: 'gpu: NVIDIA A100 80GB; net: NVLink' },
  { name: 'A100 #3', parentName: 'srv-gpu-02', specs: 'gpu: NVIDIA A100 80GB; net: NVLink' },
  { name: 'A100 #4', parentName: 'srv-gpu-02', specs: 'gpu: NVIDIA A100 80GB; net: NVLink' },
  { name: 'H100 #1', parentName: 'srv-gpu-03', specs: 'gpu: NVIDIA H100 80GB; net: NVLink' },
  { name: 'H100 #2', parentName: 'srv-gpu-03', specs: 'gpu: NVIDIA H100 80GB; net: NVLink' },
  { name: 'H100 #3', parentName: 'srv-gpu-03', specs: 'gpu: NVIDIA H100 80GB; net: NVLink' },
  { name: 'H100 #4', parentName: 'srv-gpu-03', specs: 'gpu: NVIDIA H100 80GB; net: NVLink' },
  { name: 'Alveo U280', parentName: 'srv-fpga-11', specs: 'gpu: Xilinx Alveo U280 FPGA; ram: 8 GB HBM2' }
];

const SWITCH = { name: 'Cisco Nexus 9364C', location: 'Rack D1', specs: 'speed: 100 GbE per port; port: 64 ports; ip: 10.0.11.1' };

const SWITCH_PORT_COUNT = 24;

const SECOND_SITE = {
  name: 'uniroma',
  description: 'Universita di Roma',
  server: { name: 'rm-srv-01', location: 'Rome lab', specs: 'cpu: 2 x AMD EPYC 7543; ram: 256 GB; net: 2 x Intel E810 25GbE; disk: 2 x 1.92 TB NVMe; ip: 10.20.0.11' }
};

const STORAGE = [
  { name: 'NetApp FAS8700', location: 'Rack E1', specs: 'disk: 100 TB usable; net: 4 x 25GbE; ip: 10.0.14.1' },
  { name: 'Ceph pool research', location: 'Rack E2', specs: 'A shared pool for long running experiments' }
];

const ISO_IMAGES = [
  { name: 'ubuntu-24', displayName: 'Ubuntu 24.04 LTS', imageUrl: 'https://cloud-images.ubuntu.com/noble/current/noble-server-cloudimg-amd64.img', checksumUrl: 'https://cloud-images.ubuntu.com/noble/current/SHA256SUMS', checksumType: 'sha256', active: true },
  { name: 'ubuntu-22', displayName: 'Ubuntu 22.04 LTS', imageUrl: 'https://cloud-images.ubuntu.com/jammy/current/jammy-server-cloudimg-amd64.img', checksumUrl: 'https://cloud-images.ubuntu.com/jammy/current/SHA256SUMS', checksumType: 'sha256', active: true },
  { name: 'debian-12', displayName: 'Debian 12', imageUrl: 'https://cloud.debian.org/images/cloud/bookworm/latest/debian-12-generic-amd64.qcow2', checksumUrl: 'https://cloud.debian.org/images/cloud/bookworm/latest/SHA512SUMS', checksumType: 'sha512', active: true },
  { name: 'rocky-9', displayName: 'Rocky Linux 9', imageUrl: 'https://dl.rockylinux.org/pub/rocky/9/images/x86_64/Rocky-9-GenericCloud-Base.latest.x86_64.qcow2', checksumUrl: 'https://dl.rockylinux.org/pub/rocky/9/images/x86_64/Rocky-9-GenericCloud-Base.latest.x86_64.qcow2.CHECKSUM', checksumType: 'sha256', active: false }
];

const BOOKINGS = [
  { resourceName: 'srv-gpu-01', username: 'jsmith', title: 'Distributed training run', start: dayAt(-1, 9), end: dayAt(1, 18), isoName: 'ubuntu-24' },
  { resourceName: 'srv-gpu-01', username: 'gverdi', title: 'Fine tuning experiment', start: dayAt(1, 19), end: dayAt(4, 12), isoName: 'ubuntu-22' },
  { resourceName: 'srv-gpu-02', username: 'admin', title: 'Inference benchmark', start: dayAt(0, 14), end: dayAt(2, 20), isoName: 'ubuntu-24' },
  { resourceName: 'srv-gpu-03', username: 'gverdi', title: 'H100 scaling study', start: dayAt(-50, 8), end: dayAt(3, 8), isoName: 'ubuntu-24' },
  { resourceName: 'srv-cpu-04', username: 'admin', title: 'Kernel build farm', start: dayAt(-3, 8), end: dayAt(-1, 20), isoName: 'debian-12' },
  { resourceName: 'srv-cpu-04', username: 'jsmith', title: 'Kernel build test', start: minutesFromNow(5), end: minutesFromNow(240), isoName: 'ubuntu-24' },
  { resourceName: 'srv-cpu-05', username: 'jsmith', title: 'Benchmark rerun', start: dayAt(-1, 9), end: minutesFromNow(-20), isoName: 'ubuntu-22' },
  { resourceName: 'srv-cpu-05', username: 'gverdi', title: 'Compiler regression suite', start: dayAt(2, 9), end: dayAt(2, 17), isoName: 'debian-12' },
  { resourceName: 'srv-cpu-06', username: 'jsmith', title: 'Storage throughput test', start: dayAt(-8, 9), end: dayAt(-6, 17), isoName: 'ubuntu-24' },
  { resourceName: 'srv-cpu-07', username: 'admin', title: 'Container runtime study', start: dayAt(4, 9), end: dayAt(9, 17), isoName: 'ubuntu-22' },
  { resourceName: 'srv-net-08', username: 'gverdi', title: 'DPDK packet processing', start: dayAt(0, 0), end: dayAt(0, 12), isoName: 'debian-12' },
  { resourceName: 'srv-net-08', username: 'admin', title: 'eBPF tracing session', start: dayAt(0, 13), end: dayAt(1, 12), isoName: 'ubuntu-24' },
  { resourceName: 'srv-net-09', username: 'gverdi', title: 'Congestion control tests', start: dayAt(-1, 20), end: dayAt(0, 6), isoName: 'ubuntu-22' },
  { resourceName: 'srv-arm-10', username: 'admin', title: 'ARM portability check', start: dayAt(3, 9), end: dayAt(5, 18), isoName: 'debian-12' },
  { resourceName: 'srv-fpga-11', username: 'gverdi', title: 'FPGA synthesis', start: dayAt(1, 8), end: dayAt(1, 20), isoName: 'ubuntu-24' },
  { resourceName: 'srv-old-12', username: 'jsmith', title: 'Booked on a machine in maintenance', start: dayAt(0, 0), end: dayAt(1, 17), isoName: 'debian-12' },
  { resourceName: 'srv-cpu-07', username: 'jsmith', title: 'Lab session 1', start: dayAt(-21, 9), end: dayAt(-20, 17), isoName: 'ubuntu-24' },
  { resourceName: 'srv-arm-10', username: 'gverdi', title: 'Lab session 2', start: dayAt(-18, 9), end: dayAt(-17, 17), isoName: 'ubuntu-22' },
  { resourceName: 'srv-fpga-11', username: 'jsmith', title: 'Lab session 3', start: dayAt(-15, 9), end: dayAt(-14, 17), isoName: 'debian-12' },
  { resourceName: 'srv-cpu-07', username: 'gverdi', title: 'Lab session 4', start: dayAt(-12, 9), end: dayAt(-11, 17), isoName: 'ubuntu-24' },
  { resourceName: 'srv-arm-10', username: 'jsmith', title: 'Lab session 5', start: dayAt(-9, 9), end: dayAt(-8, 17), isoName: 'ubuntu-22' },
  { resourceName: 'Hu1/0/2', username: 'gverdi', title: 'VLAN isolation test', start: dayAt(0, 9), end: dayAt(2, 18), vlanId: '987' },
  { resourceName: 'Hu1/0/7', username: 'jsmith', title: 'Link aggregation trial', start: dayAt(-1, 9), end: dayAt(2, 17), vlanId: '987' },
  { resourceName: 'Hu1/0/15', username: 'admin', title: 'Traffic mirroring', start: dayAt(-1, 14), end: dayAt(1, 10), vlanId: '120' },
  { resourceName: 'NetApp FAS8700', username: 'gverdi', title: 'Dataset staging', start: dayAt(-3, 9), end: dayAt(6, 18) }
];

const STATUS_CHANGES = [
  { resourceName: 'srv-old-12', status: 'MAINTENANCE' },
  { resourceName: 'Hu1/0/13', status: 'MAINTENANCE' },
  { resourceName: 'Hu1/0/14', status: 'UNAVAILABLE' }
];

/**
 * Logs in to Keycloak with a username and password, as a script client.
 * @param {Object} credentials - The username and password
 * @returns {Promise<string>} The access token
 */
export const requestAccessToken = async ({ username, password }) => {
  const response = await fetch(`${KEYCLOAK_URL}/realms/${REALM}/protocol/openid-connect/token`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/x-www-form-urlencoded' },
    body: new URLSearchParams({ grant_type: 'password', client_id: CLIENT_ID, username, password })
  });
  if (!response.ok) {
    throw new Error(`Keycloak refused the login for ${username} (${response.status}): ${await response.text()}`);
  }
  return (await response.json()).access_token;
};

/**
 * Creates a small client for the backend API that sends the given token.
 * @param {string} accessToken - A token from requestAccessToken
 * @returns {Function} call(method, path, body) resolving to the parsed response
 */
export const createApiClient = (accessToken) => async (method, path, body) => {
  const response = await fetch(`${API_URL}${path}`, {
    method,
    headers: { Authorization: `Bearer ${accessToken}`, 'Content-Type': 'application/json' },
    body: body === undefined ? undefined : JSON.stringify(body)
  });
  const text = await response.text();
  if (!response.ok) {
    throw new Error(`${method} ${path} answered ${response.status}: ${text}`);
  }
  return text ? JSON.parse(text) : null;
};

const readList = (payload) => (Array.isArray(payload) ? payload : payload?.content || []);

const main = async () => {
  const callApi = createApiClient(await requestAccessToken(ADMIN));
  const summary = { created: 0, existing: 0, failed: [] };

  const ensure = async (label, existingItem, create) => {
    if (existingItem) {
      summary.existing += 1;
      return existingItem;
    }
    try {
      const createdItem = await create();
      summary.created += 1;
      console.log(`created ${label}`);
      return createdItem;
    } catch (error) {
      summary.failed.push(`${label}: ${error.message}`);
      return null;
    }
  };

  const site = readList(await callApi('GET', '/sites')).find((candidate) => candidate.name === SITE_NAME);
  if (!site) {
    throw new Error(`Site "${SITE_NAME}" not found. Is the Keycloak realm imported?`);
  }

  const existingTypes = readList(await callApi('GET', '/resource-types'));
  const typeIdByName = {};
  for (const type of RESOURCE_TYPES) {
    const savedType = await ensure(
      `resource type ${type.name}`,
      existingTypes.find((candidate) => candidate.name === type.name && candidate.siteId === site.id),
      () => callApi('POST', '/resource-types', { ...type, siteId: site.id })
    );
    if (savedType) typeIdByName[type.name] = savedType.id;
  }

  const existingResources = readList(await callApi('GET', '/resources'));
  const resourceIdByName = Object.fromEntries(existingResources.map((resource) => [resource.name, resource.id]));

  const ensureResource = async ({ name, specs, location, typeName, parentName }) => {
    const savedResource = await ensure(
      `resource ${name}`,
      existingResources.find((candidate) => candidate.name === name),
      () =>
        callApi('POST', '/resources', {
          name,
          specs,
          location,
          status: 'ACTIVE',
          typeId: typeIdByName[typeName],
          siteId: site.id,
          parentId: parentName ? resourceIdByName[parentName] : null
        })
    );
    if (savedResource) resourceIdByName[name] = savedResource.id;
  };

  for (const server of SERVERS) await ensureResource({ ...server, typeName: 'Server' });
  for (const device of ATTACHED_DEVICES) {
    const parent = SERVERS.find((server) => server.name === device.parentName);
    await ensureResource({ ...device, location: parent.location, typeName: 'GPU' });
  }
  await ensureResource({ ...SWITCH, typeName: 'Switch' });
  for (let portNumber = 1; portNumber <= SWITCH_PORT_COUNT; portNumber += 1) {
    await ensureResource({
      name: `Hu1/0/${portNumber}`,
      specs: `port: Hu1/0/${portNumber}; speed: 100 GbE; vlan: 10; ip: 10.0.11.${portNumber}`,
      location: SWITCH.location,
      typeName: 'Switch port',
      parentName: SWITCH.name
    });
  }
  for (const storage of STORAGE) await ensureResource({ ...storage, typeName: 'Storage' });

  const existingSites = readList(await callApi('GET', '/sites'));
  const secondSite = await ensure(
    `site ${SECOND_SITE.name}`,
    existingSites.find((candidate) => candidate.name === SECOND_SITE.name),
    () => callApi('POST', '/sites?isPrivate=false', { name: SECOND_SITE.name, description: SECOND_SITE.description })
  );
  if (secondSite) {
    const secondSiteServerType = await ensure(
      `resource type Server at ${SECOND_SITE.name}`,
      existingTypes.find((candidate) => candidate.name === 'Server' && candidate.siteId === secondSite.id),
      () => callApi('POST', '/resource-types', { name: 'Server', color: '#1976d2', siteId: secondSite.id })
    );
    if (secondSiteServerType) {
      await ensure(
        `resource ${SECOND_SITE.server.name}`,
        existingResources.find((candidate) => candidate.name === SECOND_SITE.server.name),
        () =>
          callApi('POST', '/resources', {
            ...SECOND_SITE.server,
            status: 'ACTIVE',
            typeId: secondSiteServerType.id,
            siteId: secondSite.id,
            parentId: null
          })
      );
    }
  }

  // The backend refuses an image whose URL it cannot reach, and these URLs are real download
  // servers on the internet. One of them answering slowly once is not a reason to fail a run,
  // so each image is tried a few times before it counts as failed.
  const createImage = async (image) => {
    for (let attempt = 1; ; attempt += 1) {
      try {
        return await callApi('POST', '/iso-images', image);
      } catch (error) {
        if (attempt === IMAGE_ATTEMPTS) throw error;
        console.log(`operating system image ${image.displayName} refused, trying again: ${error.message}`);
        await new Promise((resume) => setTimeout(resume, IMAGE_RETRY_DELAY_MILLISECONDS));
      }
    }
  };

  const existingImages = readList(await callApi('GET', '/iso-images/admin'));
  const imageIdByName = {};
  for (const image of ISO_IMAGES) {
    const savedImage = await ensure(
      `operating system image ${image.displayName}`,
      existingImages.find((candidate) => candidate.name === image.name),
      () => createImage(image)
    );
    if (savedImage) imageIdByName[image.name] = savedImage.id;
  }

  const users = readList(await callApi('GET', '/users'));
  const userIdByUsername = Object.fromEntries(users.map((user) => [user.username, user.id]));

  const existingBookings = readList(await callApi('GET', '/events'));
  const isBookingMissing = (booking) =>
    !existingBookings.some(
      (candidate) => candidate.resourceId === resourceIdByName[booking.resourceName] && candidate.title === booking.title
    );

  const resourcesBeforeBooking = readList(await callApi('GET', '/resources'));
  for (const change of STATUS_CHANGES) {
    const resource = resourcesBeforeBooking.find((candidate) => candidate.name === change.resourceName);
    const needsBooking = BOOKINGS.some((booking) => booking.resourceName === change.resourceName && isBookingMissing(booking));
    if (resource && needsBooking && resource.status !== 'ACTIVE') {
      await callApi('PATCH', `/resources/${resource.id}/status?status=ACTIVE`);
    }
  }

  for (const booking of BOOKINGS) {
    const resourceId = resourceIdByName[booking.resourceName];
    await ensure(
      `booking "${booking.title}" on ${booking.resourceName}`,
      existingBookings.find((candidate) => candidate.resourceId === resourceId && candidate.title === booking.title),
      () =>
        callApi('POST', '/events', {
          title: booking.title,
          description: `${booking.title} on ${booking.resourceName}`,
          start: booking.start,
          end: booking.end,
          resourceId,
          userId: userIdByUsername[booking.username],
          customParameters: booking.vlanId ? JSON.stringify({ vlan_id: booking.vlanId }) : null,
          ...(booking.isoName && { osSelectionType: 'STANDARD', selectedIsoId: imageIdByName[booking.isoName] })
        })
    );
  }

  const resourcesAfterSeeding = readList(await callApi('GET', '/resources'));
  for (const change of STATUS_CHANGES) {
    const resource = resourcesAfterSeeding.find((candidate) => candidate.name === change.resourceName);
    if (!resource || resource.status === change.status) continue;
    try {
      await callApi('PATCH', `/resources/${resource.id}/status?status=${change.status}`);
      console.log(`set ${change.resourceName} to ${change.status}`);
    } catch (error) {
      summary.failed.push(`status of ${change.resourceName}: ${error.message}`);
    }
  }

  console.log(`\n${summary.created} created, ${summary.existing} already there, ${summary.failed.length} failed`);
  summary.failed.forEach((failure) => console.log(`  failed ${failure}`));
  console.log(`repeat this exact run with SEED_NOW=${runClock.toISOString()}`);
  if (summary.failed.length > 0) process.exitCode = 1;
};

// Only seed when run as a program. The tests and the BareMetalHost generator import this
// file for its data, and importing it must not write to anybody's database.
if (process.argv[1] && import.meta.url === pathToFileURL(process.argv[1]).href) {
  main().catch((error) => {
    console.error(error.message);
    process.exitCode = 1;
  });
}
