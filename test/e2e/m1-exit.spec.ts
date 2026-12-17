// The M1 exit demo against the real image (CARD-M1-48; SPEC-004 SEC-004,
// SEC-005, SEC-064): first-run setup with the token from the server log, sign
// in, the empty inventory in English and Vietnamese, sign out; the API refuses
// requests without credentials and cookie writes without the CSRF header; an
// idle session ends and the UI returns to the sign-in page.
import { execFileSync } from 'node:child_process';
import { randomBytes } from 'node:crypto';
import { fileURLToPath } from 'node:url';
import { expect, test, type Page } from '@playwright/test';

const stack = fileURLToPath(new URL('./stack.sh', import.meta.url));
const username = 'e2e-admin';
// Generated for this run only and never printed.
const password = randomBytes(18).toString('base64url');

// The idle timeout of the stack (stack.sh) plus a margin.
const idleTimeoutMs = 5 * 60_000;
const idleMarginMs = 30_000;

/** The setup token the server printed to its console, read from the container log. */
function setupToken(): string {
  const log = execFileSync('sh', [stack, 'logs'], { encoding: 'utf8' });
  const tokens = [...log.matchAll(/Setup token: (\S+)/g)].map((m) => m[1]);
  const token = tokens.at(-1);
  if (token === undefined) throw new Error('no setup token in the server log');
  return token;
}

async function signIn(page: Page) {
  await page.goto('/login');
  await page.locator('#login-username').fill(username);
  await page.locator('#login-password').fill(password);
  await page.locator('form button[type="submit"]').click();
  await expect(page).toHaveURL(/\/$/);
}

// The select sits inside its <label>, so its accessible name is the label
// text followed by the selected option ("Language English").
const language = (page: Page) => page.getByRole('combobox', { name: /^(Language|Ngôn ngữ)(\s|$)/ });

test.describe.configure({ mode: 'serial' });

test('the API refuses a request without credentials', async ({ request }) => {
  const response = await request.get('/api/v1/auth/me');
  expect(response.status()).toBe(401);
  expect((await response.json()).code).toBe('unauthenticated');
});

test('setup, sign in, the empty inventory in English and Vietnamese, sign out', async ({ page, baseURL }) => {
  await page.goto('/');
  await expect(page).toHaveURL(/\/setup$/);
  await page.locator('#setup-token').fill(setupToken());
  await page.locator('#setup-username').fill(username);
  await page.locator('#setup-display-name').fill('E2E administrator');
  await page.locator('#setup-password').fill(password);
  await page.locator('#setup-repeat').fill(password);
  await page.getByRole('button', { name: 'Create administrator' }).click();
  await expect(page).toHaveURL(/\/$/);

  // Setup signs the administrator in; sign out and in again with the form.
  await page.getByRole('button', { name: 'Sign out' }).click();
  await expect(page).toHaveURL(/\/login$/);
  await signIn(page);

  await page.getByRole('link', { name: 'Inventory' }).click();
  await expect(page).toHaveURL(/\/inventory$/);
  await expect(page.getByText('No devices yet. Discovery arrives in M2.')).toBeVisible();

  await language(page).selectOption('vi');
  await expect(page.getByText('Chưa có thiết bị nào. Chức năng dò tìm thiết bị sẽ có từ M2.')).toBeVisible();
  await expect(page.getByRole('link', { name: 'Kho thiết bị' })).toBeVisible();

  // A cookie-authenticated write without X-ONM-Request is refused (SEC-005).
  const refused = await page.request.post('/api/v1/auth/logout', { headers: { Origin: baseURL ?? '' } });
  expect(refused.status()).toBe(403);
  expect((await refused.json()).code).toBe('csrf-check-failed');

  await page.getByRole('button', { name: 'Đăng xuất' }).click();
  await expect(page).toHaveURL(/\/login$/);
});

test('an idle session ends and the UI returns to the sign-in page', async ({ page }) => {
  test.setTimeout(idleTimeoutMs + idleMarginMs + 2 * 60_000);
  await signIn(page);
  await page.goto('/inventory');
  await expect(page).toHaveURL(/\/inventory$/);
  const current = await language(page).inputValue();

  // Nothing calls the server while the page sits idle.
  await page.waitForTimeout(idleTimeoutMs + idleMarginMs);

  // Changing the language saves it to the account: the server answers
  // unauthenticated and the UI ends the session (SEC-004).
  await language(page).selectOption(current === 'vi' ? 'en' : 'vi');
  await expect(page).toHaveURL(/\/login$/);
  await expect(
    page.getByText(/Your session has ended\. Sign in again to continue\.|Phiên làm việc đã kết thúc\. Hãy đăng nhập lại để tiếp tục\./),
  ).toBeVisible();
});
