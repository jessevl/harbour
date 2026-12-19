/**
 * @file pwa-production.spec.ts
 * @description The production build under its own worker: the backend serves frontend/dist (built by `make e2e` and `make check`), so the worker precaches the whole shell. A reload with the network on still loads (the shell is cached without its redirect), and a reload with the network off shows Calendar's events from the device; the time from navigation start to the first event row is logged as `offline reload first content` and has a loose ceiling. Skipped when there is no build in frontend/dist.
 */
import { existsSync } from 'node:fs';
import { expect, test } from '@playwright/test';
import { login, pinClock } from './test-config';

test.skip(!existsSync('dist/sw.js'), 'no production build in frontend/dist');
test.use({
  viewport: { width: 375, height: 812 },
  storageState: { cookies: [], origins: [] },
});

const FIRST_CONTENT = '[data-testid="calendar-phone"] ul[aria-label="Events"] button';

test('a reload, online and then with no network, loads the shell and shows Calendar from the device', async ({ page, context }) => {
  test.setTimeout(90_000);
  await page.addInitScript((selector) => {
    const state = { first: 0 };
    (window as unknown as { __first: typeof state }).__first = state;
    new MutationObserver(() => {
      if (state.first === 0 && document.querySelector(selector)) state.first = performance.now();
    }).observe(document, { childList: true, subtree: true });
  }, FIRST_CONTENT);
  await login(page);
  await page.waitForFunction(() => navigator.serviceWorker.controller !== null);
  await expect(page.locator(FIRST_CONTENT).first()).toBeVisible();
  await pinClock(page);

  // Online, under the worker: the shell it kept answers the navigation.
  await page.reload();
  await expect(page.getByTestId('calendar-phone')).toBeVisible();
  await expect(page.locator(FIRST_CONTENT).first()).toBeVisible();

  await context.setOffline(true);
  try {
    await page.reload();
    await expect(page.locator(FIRST_CONTENT).first()).toBeVisible();
    const first = await page.evaluate(() => (window as unknown as { __first: { first: number } }).__first.first);
    console.log(`offline reload first content: ${Math.round(first)} ms`);
    expect(first).toBeGreaterThan(0);
    expect(first).toBeLessThan(3000);
  } finally {
    await context.setOffline(false);
  }
});
