import { test, expect } from '@playwright/test';

/**
 * The backend answers the question a browser asks before it asks anything else.
 *
 * Before any cross-origin call carrying an Authorization header, a browser sends an OPTIONS
 * preflight — with no credentials, because it has not been told yet whether it is allowed
 * to send them. A backend that authenticates that request refuses it, the browser never
 * makes the real call, and every page renders empty with "Failed to fetch".
 *
 * This is here as its own test, rather than left to the journeys, because when it breaks
 * every journey breaks at once and none of them says why. A named test turns "nothing
 * loads" into one sentence.
 *
 * It is also something no test that calls the API server to server can reach: OPTIONS is
 * not an operation in the OpenAPI document, and such a test sends its token with the first
 * request. Preflight is browser behaviour, so every operation can answer correctly while the
 * frontend cannot reach the service at all. The Go backend once did exactly that.
 */

const API = process.env.API_URL || 'http://localhost:28080/api';
const FRONTEND = process.env.FRONTEND_URL || 'http://localhost:23000';

test('a preflight is answered without demanding a token', async ({ request }) => {
  const response = await request.fetch(`${API}/resources`, {
    method: 'OPTIONS',
    headers: {
      Origin: FRONTEND,
      'Access-Control-Request-Method': 'GET',
      'Access-Control-Request-Headers': 'authorization'
    }
  });

  expect(
    response.status(),
    'a browser sends this one unauthenticated, so answering 401 makes the frontend unusable'
  ).toBeLessThan(300);

  const allowedOrigin = response.headers()['access-control-allow-origin'];
  expect(allowedOrigin, 'the frontend origin has to be allowed').toBe(FRONTEND);
  expect(response.headers()['access-control-allow-headers'] || '').toContain('authorization');
});
