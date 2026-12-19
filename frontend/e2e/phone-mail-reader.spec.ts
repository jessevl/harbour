/**
 * @file phone-mail-menus-recipients.spec.ts
 * @description The phone reader at 390x844 on the seeded household: a mail opened from search is titled by its subject and Back returns to the results; the reader's head is one line and its extras one folded row that opens, so the text starts in the first third of the screen; the inbox shows 6 rows or more before any scrolling; Reply from the bar is addressed to the sender only.
 */
import { expect, test } from '@playwright/test';
import { draftIds, putBack } from './compose-helpers';
import { openMail, openThread } from './mail-open';

test.use({ viewport: { width: 390, height: 844 }, hasTouch: true });

let keep = new Set<string>();
test.beforeEach(async ({ request }) => {
  keep = await draftIds(request);
});
test.afterEach(async ({ request }) => {
  await putBack(request, keep);
});

test('a mail opened from search is titled by its subject, Back returns to the results, and its text starts early', async ({ page }) => {
  await openMail(page);
  await page.getByRole('searchbox', { name: 'Search mail' }).fill('sports day');
  await page.keyboard.press('Enter');
  await page.getByTestId('search-hit').first().tap();
  await expect(page.getByTestId('thread-pane')).toBeVisible();
  await expect(page.getByTestId('shell-crumb').or(page.getByRole('heading', { level: 1 }).first())).toContainText('Sports day');
  await expect(page.getByText('Search', { exact: true })).toHaveCount(0);
  const fold = page.getByTestId('phone-fold');
  await expect(fold).toBeVisible();
  await expect(fold).toContainText('found in this mail');
  const start = await page.getByTestId('thread-pane').getByText('Dear parents').boundingBox();
  expect(start?.y ?? 9999).toBeLessThan(844 / 3);
  await fold.getByRole('button').tap();
  await expect(page.getByTestId('found')).toBeVisible();
  await expect(page.getByTestId('found')).not.toContainText('Nothing is added');
  await page.getByRole('button', { name: /^Back/ }).first().tap();
  await expect(page.getByTestId('search-hit').first()).toBeVisible();
});

test('the inbox shows 6 rows before scrolling, and Reply goes to the sender only', async ({ page }) => {
  await openMail(page);
  const full = await page.getByTestId('thread-list').evaluate(() => [...document.querySelectorAll('[data-testid="thread-row"]')].filter((row) => {
    const r = row.getBoundingClientRect();
    return r.top >= 0 && r.bottom <= window.innerHeight - 90;
  }).length);
  expect(full).toBeGreaterThanOrEqual(6);
  await openThread(page, 'Car pool');
  await page.getByRole('button', { name: 'Reply', exact: true }).tap();
  await expect(page.getByTestId('field-to').getByTestId('recipient')).toHaveCount(1);
  await expect(page.getByTestId('field-to').getByTestId('recipient')).toContainText('Koos Bakker');
});
