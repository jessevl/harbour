/**
 * @file connectors-visual.spec.ts
 * @description The connector pages at 1440 and 375 px in both themes: Connected accounts (with the device code open), the work feed opened on Calendars and Connected accounts with a connection's panel open, the sync dot in error for a revoked connection. Each is scanned by axe (no serious or critical problems) and, when `SHOTS_DIR` is set, photographed there for comparing by eye. Every connector this spec makes is removed again.
 */
import AxeBuilder from '@axe-core/playwright';
import { expect, test, type APIRequestContext, type BrowserContext, type Page } from '@playwright/test';
import { mkdirSync } from 'node:fs';
import { join } from 'node:path';
import { TEST_USER, login, openSignedIn, tokenFor } from './test-config';

test.describe.configure({ mode: 'serial' });
test.setTimeout(150_000);

const MILA = { email: 'mila@harbour.test', password: TEST_USER.password };
const SHOTS = process.env.SHOTS_DIR ?? '';
const SIZES = [
  { label: '1440', width: 1440, height: 900 },
  { label: '375', width: 375, height: 812 },
] as const;
const THEMES = ['light', 'dark'] as const;

async function serious(page: Page): Promise<string[]> {
  await page.evaluate(() => document.fonts.ready);
  const results = await new AxeBuilder({ page }).analyze();
  return results.violations.filter((v) => v.impact === 'serious' || v.impact === 'critical').map((v) => `${v.id}: ${v.help} (${v.nodes.map((n) => n.target.join(' ')).join('; ')})`);
}

async function shot(page: Page, name: string, size: string, theme: string): Promise<void> {
  if (!SHOTS) return;
  mkdirSync(SHOTS, { recursive: true });
  await page.screenshot({ path: join(SHOTS, `${name}-${size}-${theme}.png`), fullPage: false });
}

async function setTheme(page: Page, theme: (typeof THEMES)[number]): Promise<void> {
  await page.addInitScript((value) => {
    window.localStorage.setItem('harbour-settings', JSON.stringify({ state: { theme: value, density: 'comfortable' }, version: 1 }));
  }, theme);
}

let milaState: Awaited<ReturnType<BrowserContext['storageState']>>;

test.beforeAll(async ({ browser }) => {
  test.setTimeout(120_000);
  const context = await browser.newContext({ storageState: { cookies: [], origins: [] } });
  await login(await context.newPage(), MILA);
  milaState = await context.storageState();
  await context.close();
});

async function connectICloud(request: APIRequestContext): Promise<string> {
  const headers = { Authorization: await tokenFor(request, MILA) };
  const response = await request.post('/api/connect/icloud', { headers, data: { email: 'mila@icloud.com', appPassword: 'abcd-efgh-ijkl-mnop', calendar: true, contacts: 'keep', mail: false } });
  expect(response.status()).toBe(201);
  const body: unknown = await response.json();
  return typeof body === 'object' && body !== null && 'id' in body && typeof body.id === 'string' ? body.id : '';
}

async function removeAll(request: APIRequestContext, ids: readonly string[]): Promise<void> {
  const headers = { Authorization: await tokenFor(request, MILA) };
  for (const id of ids) await request.delete(`/api/connectors/${id}`, { headers, data: { keep: false } });
}

for (const size of SIZES) {
  for (const theme of THEMES) {
    test.describe(`${size.label} px, ${theme}`, () => {
      test.use({ viewport: { width: size.width, height: size.height } });

      test('Connectors, with the device code open', async ({ page, request }) => {
        await setTheme(page, theme);
        const headers = { Authorization: await tokenFor(request, MILA) };
        await request.post('/api/fake/connectors/microsoft/hold', { headers });
        await openSignedIn(page, '/settings/connectors');
        await page.getByRole('region', { name: 'Connect an account' }).getByRole('button', { name: /^Microsoft/ }).click();
        const card = page.getByTestId('connect-microsoft');
        await expect(card).toBeVisible();
        await card.getByRole('button', { name: 'Get a sign-in code' }).click();
        await expect(card.getByTestId('device-code')).toBeVisible();
        await card.scrollIntoViewIfNeeded();
        await shot(page, 'H11-connectors-code', size.label, theme);
        expect(await serious(page)).toEqual([]);
        await card.getByRole('button', { name: 'Cancel' }).click();
        await page.goto('/settings/connectors');
        await expect(page.getByTestId('client-ids')).toBeVisible();
        await shot(page, 'H11-connectors', size.label, theme);
        expect(await serious(page)).toEqual([]);
        await request.post('/api/fake/connectors/microsoft/approve', { headers });
      });

      test('the Work ICS feed', async ({ page }) => {
        await setTheme(page, theme);
        await openSignedIn(page, '/settings/calendars');
        await page.getByTestId('work-feed-row').getByRole('button').first().click();
        const feed = page.getByTestId('work-feed');
        await expect(feed.getByTestId('feed-state')).toHaveText('Up to date');
        await expect(feed.getByTestId('who-sees')).toBeVisible();
        await shot(page, 'H9-work-feed', size.label, theme);
        expect(await serious(page)).toEqual([]);
        await feed.getByRole('tab', { name: 'History' }).click();
        await expect(feed.getByTestId('feed-history')).toBeVisible();
        expect(await serious(page)).toEqual([]);
      });

      test('Connected accounts with a connection open, and the sync dot when it is revoked', async ({ browser, request }) => {
        const id = await connectICloud(request);
        try {
          const context = await browser.newContext({ storageState: milaState, viewport: { width: size.width, height: size.height } });
          const page = await context.newPage();
          await setTheme(page, theme);
          await openSignedIn(page, '/settings/connectors');
          await page.getByTestId('connection').filter({ hasText: 'iCloud' }).getByRole('button').first().click();
          await expect(page.getByTestId('connected-account')).toBeVisible();
          await page.getByTestId('connected-account').scrollIntoViewIfNeeded();
          await shot(page, 'H10-people-panel', size.label, theme);
          expect(await serious(page)).toEqual([]);

          await request.post('/api/fake/connectors/icloud/revoke', { headers: { Authorization: await tokenFor(request, MILA) } });
          await request.post(`/api/connectors/${id}/sync`, { headers: { Authorization: await tokenFor(request, MILA) } });
          await expect(page.getByTestId('sync-dot').first()).toHaveAttribute('data-state', 'error', { timeout: 60_000 });
          await shot(page, 'SH3-dot-revoked', size.label, theme);
          expect(await serious(page)).toEqual([]);
          await context.close();
        } finally {
          await request.post('/api/fake/connectors/icloud/restore', { headers: { Authorization: await tokenFor(request, MILA) } });
          await removeAll(request, [id]);
        }
      });
    });
  }
}
