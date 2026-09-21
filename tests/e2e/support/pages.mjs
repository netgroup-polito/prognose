import { expect } from '@playwright/test';

/**
 * The navigation is behind a burger at the width the tests run, so anything that asserts on
 * what a person can reach has to open it first.
 */
export const openNavigation = async (page) => {
  await page.getByRole('button', { name: 'Open navigation' }).click();
  // The sections are Mantine NavLinks with component="button", not anchors, so they are
  // buttons to everything including a screen reader.
  await expect(page.getByRole('button', { name: 'Calendar' })).toBeVisible();
};

/** The sections the signed-in person is offered, in the order they are offered them. */
export const offeredSections = async (page) => {
  const drawer = page.getByRole('dialog');
  return (await drawer.getByRole('button').allInnerTexts()).map((text) => text.trim()).filter(Boolean);
};

/**
 * Collects any API response with a 4xx or 5xx status, so a test can assert none occurred.
 *
 * Call this at the start of a test. Most of the frontend catches failed calls and renders an
 * empty list with no message, so for several endpoints watching the network is the only way
 * to see that anything went wrong.
 */
export const watchForRefusedCalls = (page) => {
  const refused = [];
  page.on('response', (response) => {
    if (response.url().includes('/api/') && response.status() >= 400) {
      refused.push(`${response.status()} ${response.request().method()} ${new URL(response.url()).pathname}`);
    }
  });
  return refused;
};
