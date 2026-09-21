import { test, expect } from '@playwright/test';

/**
 * Checks that a signed-in user sees the seeded machines on the resource explorer page.
 *
 * The assertions name specific machines rather than counting rows. The frontend has no
 * TypeScript and no schema validation, and 23 places where it falls back to an empty array
 * if a response is not the shape it expects. A changed response therefore renders an empty
 * list, or rows with blank labels, and raises nothing. Counting rows would not detect
 * either; looking for the text srv-gpu-01 detects both.
 */

test.use({ storageState: '.playwright/sessions/jsmith.json' });

test('the resource explorer lists machines by name and by what they are', async ({ page }) => {
  const failures = [];
  page.on('response', (response) => {
    if (response.url().includes('/api/') && response.status() >= 400) {
      failures.push(`${response.status()} ${response.url()}`);
    }
  });

  await page.goto('/resources');

  await expect(page.getByText('srv-gpu-01').first()).toBeVisible();
  await expect(page.getByText('srv-cpu-04').first()).toBeVisible();

  // rm-srv-01 belongs to uniroma, a different site, and appears here because uniroma is
  // public. That crosses the site boundary, so it is worth pinning: if site visibility ever
  // changes, this is where it shows up.
  await expect(page.getByText('rm-srv-01').first()).toBeVisible();

  expect(failures, 'the page asked for something the backend refused').toEqual([]);
});

test('a machine out of service is shown as out of service', async ({ page }) => {
  await page.goto('/resources');

  // srv-old-12 is the one the seed puts into maintenance. If status stopped arriving, or
  // its values changed, the badge falls through to a default and this fails — which is the
  // whole reason to assert on it rather than on the machine merely being listed.
  const machine = page.getByText('srv-old-12').first();
  await expect(machine).toBeVisible();

  await expect(page.getByText(/maintenance/i).first()).toBeVisible();
});
