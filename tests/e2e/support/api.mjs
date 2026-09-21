/**
 * Talks to the backend the way the frontend does: a real Keycloak token, real HTTP.
 *
 * Used by the tests that are about what happens *after* a booking exists, where driving the
 * calendar form would add nothing but ways to be flaky.
 */

const KEYCLOAK_URL = process.env.KEYCLOAK_URL || 'http://localhost:28180';
const API_URL = process.env.API_URL || 'http://localhost:28080/api';
const REALM = 'resource-management';
const CLIENT_ID = 'resource-management-app';

export const signIn = async (username, password = 'password') => {
  const response = await fetch(`${KEYCLOAK_URL}/realms/${REALM}/protocol/openid-connect/token`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/x-www-form-urlencoded' },
    body: new URLSearchParams({ grant_type: 'password', client_id: CLIENT_ID, username, password })
  });
  if (!response.ok) throw new Error(`Keycloak refused ${username}: ${response.status}`);
  return (await response.json()).access_token;
};

export const asUser = async (username) => {
  const token = await signIn(username);
  return async (method, path, body) => {
    const response = await fetch(`${API_URL}${path}`, {
      method,
      headers: { Authorization: `Bearer ${token}`, 'Content-Type': 'application/json' },
      body: body === undefined ? undefined : JSON.stringify(body)
    });
    const text = await response.text();
    if (!response.ok) throw new Error(`${method} ${path} answered ${response.status}: ${text}`);
    return text ? JSON.parse(text) : null;
  };
};

const asList = (payload) => (Array.isArray(payload) ? payload : payload?.content || []);

export const findByName = async (callApi, path, name) => {
  const found = asList(await callApi('GET', path)).find((candidate) => candidate.name === name);
  if (!found) throw new Error(`no ${name} in ${path}`);
  return found;
};

/**
 * Removes a booking this suite made earlier, so a test can be run twice against a stack
 * somebody kept running. Without it the second run collides with the first and reports a
 * booking conflict, which is true but not what it was asking about.
 */
export const forgetPreviousBooking = async (callApi, title) => {
  const existing = asList(await callApi('GET', '/events')).filter((booking) => booking.title === title);
  for (const booking of existing) {
    await callApi('DELETE', `/events/${booking.id}`);
  }
};

/**
 * Picks machines that are free for the next couple of hours and have a BareMetalHost in the
 * test cluster.
 *
 * A provisioning test cannot name a machine directly. The seed gives every server at least
 * one booking, and several of those span the current day, so whether a given machine is free
 * depends on what time the suite is run. Choosing at runtime removes that.
 *
 * srv-old-12 is excluded because it declares no BMC address in its specs, so
 * generate-hosts.mjs does not create a BareMetalHost for it.
 */
export const freeMachines = async (callApi, howMany) => {
  const soon = Date.now() + 60 * 1000;
  const later = soon + 2 * 60 * 60 * 1000;

  const bookings = asList(await callApi('GET', '/events'));
  const busy = new Set(
    bookings
      .filter((booking) => new Date(booking.start).getTime() < later && new Date(booking.end).getTime() > soon)
      .map((booking) => booking.resourceId)
  );

  const free = asList(await callApi('GET', '/resources')).filter(
    (resource) =>
      resource.typeName === 'Server' && resource.name !== 'srv-old-12' && resource.status === 'ACTIVE' && !busy.has(resource.id)
  );

  if (free.length < howMany) {
    throw new Error(
      `needed ${howMany} machines free for the next two hours, found ${free.length}: ${free.map((r) => r.name).join(', ')}`
    );
  }
  return free.slice(0, howMany);
};

/** A booking that starts soon enough for the event processor's five-minute window. */
export const bookShortly = async (callApi, { resourceName, imageName, title, userId }) => {
  const resource = await findByName(callApi, '/resources', resourceName);
  const image = await findByName(callApi, '/iso-images/admin', imageName);
  const start = new Date(Date.now() + 60 * 1000);
  const end = new Date(start.getTime() + 60 * 60 * 1000);

  const booking = await callApi('POST', '/events', {
    title,
    description: title,
    start: start.toISOString(),
    end: end.toISOString(),
    resourceId: resource.id,
    userId,
    osSelectionType: 'STANDARD',
    selectedIsoId: image.id
  });

  return { booking, resource, image };
};
