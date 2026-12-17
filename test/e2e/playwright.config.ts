// End-to-end test of the M1 exit demo (CARD-M1-48). The stack comes from
// stack.sh ("make e2e-up"); this file only points the browser at it.
import { defineConfig, devices } from '@playwright/test';

const port = process.env.E2E_HTTPS_PORT ?? '18443';

export default defineConfig({
  testDir: '.',
  testMatch: '*.spec.ts',
  outputDir: 'test-results',
  // One server and one administrator: the steps run in order, never in parallel.
  fullyParallel: false,
  workers: 1,
  retries: 0,
  forbidOnly: true,
  // The session expiry test waits out the 5-minute idle timeout.
  timeout: 9 * 60_000,
  expect: { timeout: 15_000 },
  reporter: [['list']],
  use: {
    baseURL: `https://127.0.0.1:${port}`,
    // The stack's certificate is the server's own self-signed one.
    ignoreHTTPSErrors: true,
    trace: 'retain-on-failure',
    screenshot: 'only-on-failure',
    locale: 'en-US',
  },
  projects: [{ name: 'chromium', use: { ...devices['Desktop Chrome'] } }],
});
