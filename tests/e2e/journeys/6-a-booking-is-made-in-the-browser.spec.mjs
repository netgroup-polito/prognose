import { test, expect } from '@playwright/test';
import { asUser, forgetPreviousBooking } from '../support/api.mjs';
import { watchForRefusedCalls } from '../support/pages.mjs';

/**
 * Books a resource and cancels the booking, both through the pages, as a person would.
 *
 * Every other write in this suite goes through the API from Node, which sends no Origin
 * header, so none of them is subject to CORS. A browser sends Origin with every write, even
 * to an API on the same host, and the backend compares it with FRONTEND_APP_URL. When that
 * comparison was wrong, every booking made in a browser was refused with 403 while every
 * test here still passed. This journey is the only place a browser writes.
 *
 * The resource is a storage pool the seed never books, so it is free whenever the suite runs,
 * and a storage booking asks for no operating system and sends nothing to the Metal3
 * provisioner.
 */

const RESOURCE = 'Ceph pool research';
const TITLE = 'Booked in the browser';

test.use({ storageState: '.playwright/sessions/jsmith.json' });

test('jsmith books a resource in the calendar and cancels it from My Bookings', async ({ page }) => {
  // A run against a stack that was kept running may have left this booking behind.
  await forgetPreviousBooking(await asUser('admin'), TITLE);

  const refused = watchForRefusedCalls(page);

  await page.goto('/calendar');
  await page.getByRole('button', { name: 'New Booking' }).click();

  const form = page.getByRole('dialog', { name: 'New Booking' });
  await form.getByRole('textbox', { name: 'Title' }).fill(TITLE);
  await form.getByRole('combobox', { name: 'Resource' }).fill('Ceph');
  await page.getByRole('option', { name: new RegExp(RESOURCE) }).click();

  // The form proposes a period starting in five minutes, which the seed leaves free on this
  // pool. The button is enabled only once the backend has confirmed that.
  const book = form.getByRole('button', { name: `Book ${RESOURCE}` });
  await expect(book).toBeEnabled();

  const [created] = await Promise.all([
    page.waitForResponse((response) => response.request().method() === 'POST' && /\/api\/events$/.test(response.url())),
    book.click()
  ]);
  expect(await created.request().headerValue('origin'), 'a browser write carries an Origin header').toBeTruthy();
  expect(created.status(), `creating the booking was answered ${created.status()}`).toBeLessThan(300);
  await expect(form).toBeHidden();

  await page.goto('/mybookings');
  await page.getByRole('tab', { name: /Upcoming/ }).click();
  const row = page.getByRole('listitem').filter({ hasText: TITLE });
  await expect(row).toContainText(RESOURCE);
  await row.getByRole('button', { name: 'View in calendar' }).click();

  const editor = page.getByRole('dialog', { name: 'Edit Booking' });
  await expect(editor.getByRole('textbox', { name: 'Title' })).toHaveValue(TITLE);

  const [deleted] = await Promise.all([
    page.waitForResponse((response) => response.request().method() === 'DELETE' && /\/api\/events\/\d+$/.test(response.url())),
    editor.getByRole('button', { name: 'Delete' }).click()
  ]);
  expect(deleted.status(), `cancelling the booking was answered ${deleted.status()}`).toBeLessThan(300);
  await expect(editor).toBeHidden();

  const remaining = await (await asUser('jsmith'))('GET', '/events/my-events');
  expect(remaining.map((booking) => booking.title), 'the cancelled booking is still listed').not.toContain(TITLE);

  expect(refused, 'the pages asked for something the backend refused').toEqual([]);
});
