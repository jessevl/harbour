/**
 * @file mail-visual.spec.ts
 * @description Mail: the sports day letter beside the Inbox and the car pool thread at 1440 px, the phone's Mail tab and a thread sheet at 375 px, Settings › Mail accounts at 1440 px, each in light, and also in dark. What varies between runs is hidden by e2e/visual-mask.css (avatars, the status line, the times) and masks over the tools pill and the clay pictures. Baselines come from the Playwright container only (make e2e-visual-update); the screens are compared by eye (docs/design/README.md). When HARBOUR_SHOTS names a folder the pages are also written there for that comparison.
 */
import { expect, test, type Page } from '@playwright/test';
import { mkdirSync } from 'node:fs';
import { join } from 'node:path';
import { adminToken } from './test-config';
import { openMail, openThread, type Theme } from './mail-open';

const STYLE = 'e2e/visual-mask.css';
const SHOTS = process.env.HARBOUR_SHOTS;

test.describe.configure({ mode: 'serial' });

/** The status line under Mail shows only while a draft or a scheduled mail exists (and moves the list up when it does), so the screens are taken with none, whatever an earlier spec left. */
test.beforeEach(async ({ request }) => {
  const headers = { Authorization: await adminToken(request) };
  const outbox: Array<{ id: string }> = await (await request.get('/api/mail/outbox', { headers })).json();
  for (const row of outbox) await request.delete(`/api/mail/outbox/${row.id}`, { headers });
  const drafts: Array<{ id: string }> = await (await request.get('/api/mail/drafts', { headers })).json();
  for (const draft of drafts) await request.delete(`/api/mail/drafts/${draft.id}`, { headers });
});

async function settle(page: Page): Promise<void> {
  await page.evaluate(() => document.fonts.ready);
  // The clay mailbox draws on a canvas after its chunk loads.
  await page.locator('[data-picture="mail"] canvas').first().waitFor({ state: 'visible', timeout: 10_000 }).catch(() => undefined);
  await page.waitForTimeout(600);
}

async function snap(page: Page, name: string): Promise<void> {
  // The pointer rests on the row that was just opened, which shows its "more" button; a shot never depends on where the pointer was left.
  await page.mouse.move(0, 0);
  await settle(page);
  if (SHOTS) {
    mkdirSync(SHOTS, { recursive: true });
    await page.screenshot({ path: join(SHOTS, `${name}.png`) });
  }
  await expect(page).toHaveScreenshot(`${name}.png`, {
    stylePath: STYLE,
    mask: [page.getByRole('toolbar', { name: 'Tools' }), page.locator('[data-picture]'), page.getByTestId('message-frame')],
    maxDiffPixels: 600,
  });
}

for (const theme of ['light', 'dark'] as const satisfies readonly Theme[]) {
  test.describe(`1440 px, ${theme}`, () => {
    test.use({ viewport: { width: 1440, height: 920 } });

    test(`the sports day letter beside the Inbox, ${theme}`, { tag: '@visual' }, async ({ page }) => {
      await openMail(page, theme);
      await openThread(page, 'Sports day');
      await expect(page.getByTestId('found').getByTestId('finding')).toHaveCount(1);
      await expect(page.getByTestId('message-text')).toBeVisible();
      await snap(page, `mail-1440-${theme}`);
    });

    // Dark is shot for the Inbox only; the other screens differ from it in content, not in theme.
    if (theme === 'light') test(`the car pool thread, ${theme}`, { tag: '@visual' }, async ({ page }) => {
      await openMail(page, theme);
      await openThread(page, 'Car pool');
      await expect(page.getByTestId('message-open')).toBeVisible();
      await expect(page.getByRole('button', { name: 'Show 1 more message' })).toBeVisible();
      await snap(page, `thread-1440-${theme}`);
    });

    if (theme === 'light') test(`Settings › Mail accounts, ${theme}`, { tag: '@visual' }, async ({ page }) => {
      await openMail(page, theme);
      await page.getByRole('link', { name: 'Settings', exact: true }).first().click();
      await page.getByTestId('pane').getByRole('link', { name: 'Mail accounts' }).click();
      await expect(page.getByRole('region', { name: 'Mail accounts' }).getByTestId('mail-account')).toHaveCount(2, { timeout: 20_000 });
      await snap(page, `mail-accounts-1440-${theme}`);
    });
  });

  test.describe(`375 px, ${theme}`, () => {
    test.use({ viewport: { width: 375, height: 812 }, hasTouch: true, isMobile: true });

    if (theme === 'light') test(`the Mail tab, ${theme}`, { tag: '@visual' }, async ({ page }) => {
      await openMail(page, theme);
      await expect(page.getByTestId('phone-box')).toBeVisible();
      await snap(page, `mail-375-${theme}`);
    });

    if (theme === 'light') test(`a thread with its findings opened, ${theme}`, { tag: '@visual' }, async ({ page }) => {
      await openMail(page, theme);
      await openThread(page, 'Sports day');
      await page.getByRole('button', { name: /found in this mail/ }).click();
      await expect(page.getByTestId('found').getByTestId('finding')).toHaveCount(1);
      await snap(page, `thread-375-${theme}`);
    });
  });
}
