/**
 * @file speed-mail.spec.ts
 * @description The mail rows of the speed budget, on the seeded household: a mail view seen before in the session shows its rows in the first frame and never blanks or says "Loading", going back to a chip or to Mail from another section alike, while the server is asked again behind it (held here, so only memory can answer); a thread hovered for 150 ms opens with its content in the first frame. A watcher in the page records every frame in which the list had no rows or the pane said it was opening.
 */
import { expect, test, type Page } from '@playwright/test';
import { openMail, openUpdates, rowOf } from './mail-open';

test.use({ viewport: { width: 1440, height: 920 } });

declare global {
  interface Window {
    harbourBlank?: string[];
  }
}

/** Starts recording what a frame showed while the list or the pane was empty. */
async function watchForBlanks(page: Page): Promise<void> {
  await page.evaluate(() => {
    window.harbourBlank = [];
    const check = () => {
      // Only frames of Mail count: the Calendar on its first visit shows its own placeholder rows while its chunk loads.
      if (!location.pathname.startsWith('/mail')) {
        requestAnimationFrame(check);
        return;
      }
      const list = document.querySelector('[data-testid="thread-list"]');
      if (list && !list.querySelector('[data-testid="thread-row"]')) window.harbourBlank?.push('list without rows');
      if (document.querySelector('[data-testid="placeholder-rows"]')) window.harbourBlank?.push('placeholder rows');
      if (/Loading your mail|Opening the thread/.test(document.body.innerText)) window.harbourBlank?.push('loading words');
      requestAnimationFrame(check);
    };
    requestAnimationFrame(check);
  });
}

async function blanks(page: Page): Promise<string[]> {
  return page.evaluate(() => window.harbourBlank ?? []);
}

/** Holds every answer for a mail list until the test ends, so only memory can fill the screen. */
async function holdLists(page: Page): Promise<void> {
  await page.route('**/api/mail/boxes/**', () => new Promise<void>(() => undefined));
}

test('a mail view seen before shows its rows in the first frame', async ({ page }) => {
  await openMail(page);
  await expect(rowOf(page, 'Can you take Tim to the dentist')).toBeVisible();
  await openUpdates(page);
  await expect(rowOf(page, 'Your parcel has shipped')).toBeVisible();

  await holdLists(page);
  await watchForBlanks(page);
  await page.getByRole('link', { name: 'Back to the Inbox' }).click();
  await expect(rowOf(page, 'Can you take Tim to the dentist')).toBeVisible();
  await expect(page.getByTestId('updates-row')).toBeVisible();
  await page.getByTestId('updates-row').click();
  await expect(rowOf(page, 'Your parcel has shipped')).toBeVisible();
  await page.getByRole('link', { name: 'Calendar', exact: true }).first().click();
  await expect(page).toHaveURL(/\/calendar/);
  await page.getByRole('link', { name: 'Mail', exact: true }).first().click();
  await expect(rowOf(page, 'Can you take Tim to the dentist')).toBeVisible();
  // A frame on Calendar has no list at all; only frames of Mail count.
  expect(await blanks(page)).toEqual([]);
});

test('a thread hovered for 150 ms opens with its content in the first frame', async ({ page }) => {
  await openMail(page);
  const row = rowOf(page, 'Idris turns 8!');
  const fetched = page.waitForResponse((r) => /\/api\/mail\/threads\/[^/]+$/.test(new URL(r.url()).pathname) && r.request().method() === 'GET');
  await row.getByRole('link').hover();
  await fetched; // 120 ms after the pointer came to rest

  // The open asks again behind the kept thread; that answer never comes here.
  await page.route(/\/api\/mail\/threads\/[^/?]+(\?.*)?$/, (route) => (route.request().method() === 'GET' ? new Promise<void>(() => undefined) : route.continue()));
  await watchForBlanks(page);
  await row.getByRole('link').click();
  await expect(page.getByTestId('thread-pane')).toBeVisible();
  await expect(page.getByTestId('thread-subject')).toContainText('Idris turns 8!');
  expect(await blanks(page)).toEqual([]);
});
