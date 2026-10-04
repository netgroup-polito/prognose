import { defineConfig, devices } from '@playwright/test';

/**
 * Five journeys and one provisioning check, run against the stack in compose.yaml.
 *
 * They are few on purpose. Browser tests are the most expensive thing in this repository to
 * keep working, so each one here is the only place some whole layer can be seen at all —
 * the login redirect, the hardware seam, error rendering, role separation. Anything a
 * cheaper test can prove is proved by the cheaper test.
 *
 * Every assertion names a string the seed really created. Never a count, never "some row
 * exists": the frontend has no schema validation and twenty-three Array.isArray guards that
 * turn a changed payload into an empty list, so a test that counts rows passes happily
 * while the page renders nothing anybody can use.
 */

const FRONTEND = process.env.FRONTEND_URL || 'http://localhost:23000';

export default defineConfig({
  testDir: './journeys',
  outputDir: './.playwright',
  fullyParallel: false,
  workers: 1,
  timeout: 90_000,
  expect: { timeout: 15_000 },
  reporter: process.env.CI ? [['github'], ['list']] : [['list']],
  retries: 0,

  use: {
    baseURL: FRONTEND,
    trace: 'retain-on-failure',
    screenshot: 'only-on-failure',
    video: 'retain-on-failure'
  },

  projects: [
    {
      name: 'signed in',
      testMatch: /signin\.setup\.mjs/,
      use: { ...devices['Desktop Chrome'] }
    },
    {
      name: 'journeys',
      testMatch: /[1236]-.*\.spec\.mjs/,
      dependencies: ['signed in'],
      use: { ...devices['Desktop Chrome'] }
    },
    {
      // No browser and no session: these drive the API and read Kubernetes. Keeping them out
      // of the dependency chain matters — when the backend will not talk to a browser, every
      // journey fails and the setup fails with them, and these are what still say why.
      name: 'system',
      testMatch: /[45]-.*\.spec\.mjs/
    }
  ]
});
