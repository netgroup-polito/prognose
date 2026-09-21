import { test, expect } from '@playwright/test';
import { openNavigation, offeredSections } from '../support/pages.mjs';

/**
 * Checks which navigation sections each kind of user is offered.
 *
 * The parity suite already checks what the API answers about roles and groups. It cannot
 * check the frontend, which decides what to show by reading the token directly and matching
 * role names by suffix (role.endsWith('_site_admin')) without asking the backend. The two
 * can therefore disagree, and only a browser shows it.
 */

test.describe('a plain user', () => {
  test.use({ storageState: '.playwright/sessions/jsmith.json' });

  test('jsmith is offered the things a user does, and nothing administrative', async ({ page }) => {
    await page.goto('/');
    await openNavigation(page);

    const sections = await offeredSections(page);
    expect(sections).toContain('Calendar');
    expect(sections).toContain('My Bookings');
    expect(sections).not.toContain('Administration');
    expect(sections).not.toContain('Dashboard');
    expect(sections).not.toContain('Sites');
  });
});

test.describe('a site administrator', () => {
  test.use({ storageState: '.playwright/sessions/gverdi.json' });

  test('gverdi is offered administration, and it lists the machines of their site', async ({ page }) => {
    await page.goto('/');
    await openNavigation(page);

    expect(await offeredSections(page)).toContain('Administration');

    await page.getByRole('button', { name: 'Administration' }).click();
    await expect(page.getByText('srv-gpu-01').first()).toBeVisible();
  });
});
