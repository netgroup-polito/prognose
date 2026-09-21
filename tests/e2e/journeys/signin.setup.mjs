import { test as setup, expect } from '@playwright/test';
import { mkdirSync } from 'node:fs';

/**
 * Signs each test user in once and keeps the session, so the journeys that follow do not
 * each pay for a round trip to Keycloak.
 *
 * It is also the only place the login itself is exercised, and it covers more than it
 * looks. The app is configured with onLoad: 'login-required' and PKCE, so arriving at a
 * rendered page proves the redirect out, the authorization code exchange, the token
 * reaching the fetch client, and the realm knowing this stack's address. Nothing after
 * this means anything if it fails.
 */

export const SESSIONS = '.playwright/sessions';

// The initials are the realm's avatar attribute for each person, and asserting on them
// proves more than that a page rendered: they can only come from a token the app decoded
// and matched to a user.
const PEOPLE = [
  { username: 'admin', initials: 'MR', description: 'administers everything' },
  { username: 'gverdi', initials: 'GV', description: 'administers polito only' },
  { username: 'jsmith', initials: 'JS', description: 'books machines and administers nothing' }
];

mkdirSync(SESSIONS, { recursive: true });

for (const person of PEOPLE) {
  setup(`sign in as ${person.username}, who ${person.description}`, async ({ page }) => {
    await page.goto('/');

    // Keycloak's own form, on Keycloak's own origin.
    await page.locator('#username').fill(person.username);
    await page.locator('#password').fill('password');
    await page.locator('#kc-login').click();

    // Back in the application. Not the URL — where you land depends on your role — and not
    // a navigation link, which is behind a burger at narrow widths. The account button is
    // always there once the app is satisfied with its token, and it carries the initials of
    // whoever the token says you are.
    const account = page.getByRole('button', { name: 'Account menu' });
    await expect(account).toBeVisible({ timeout: 45_000 });
    await expect(account, 'the signed-in person is not who we signed in as').toHaveText(person.initials);

    await page.context().storageState({ path: `${SESSIONS}/${person.username}.json` });
  });
}
