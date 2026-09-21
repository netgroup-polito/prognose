import { test, expect } from '@playwright/test';
import { watchForRefusedCalls } from '../support/pages.mjs';

/**
 * Checks the My Bookings page: a user sees their own bookings and not other people's.
 *
 * Two failures are only visible here. The page sorts bookings into Now, Upcoming and Past by
 * parsing the start and end fields; if either stops arriving in the expected format,
 * new Date(undefined) produces Invalid Date and the booking appears in no tab at all, with
 * no error. And the list passes through an Array.isArray fallback, so a changed response
 * shows "You have no bookings" instead of failing.
 */

test.use({ storageState: '.playwright/sessions/jsmith.json' });

test('jsmith finds the booking that is running right now, on the machine it is on', async ({ page }) => {
  const refused = watchForRefusedCalls(page);

  await page.goto('/mybookings');

  // Seeded to have started yesterday and to run until tomorrow, so it is current whenever
  // the suite runs.
  await expect(page.getByText('Distributed training run').first()).toBeVisible();
  await expect(page.getByText('srv-gpu-01').first()).toBeVisible();

  expect(refused, 'the page asked for something the backend refused').toEqual([]);
});

test('somebody else\'s booking is not in jsmith\'s list', async ({ page }) => {
  await page.goto('/mybookings');
  await expect(page.getByText('Distributed training run').first()).toBeVisible();

  // gverdi's, on the same machine. If this appears, the list is not being filtered by owner
  // — which would be a privacy problem long before it was a display problem.
  await expect(page.getByText('Fine tuning experiment')).toHaveCount(0);
});
