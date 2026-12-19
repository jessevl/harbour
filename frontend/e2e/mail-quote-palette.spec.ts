/**
 * @file mail-quote-palette.spec.ts
 * @description Mail at 1440x900 on the seeded household: a reply opens with its quote folded on a desktop too (the cursor above it, "Show quoted text" unfolds it); Send later offers "In 1 hour" first; the search marks the matched words and shows its date row with the quick ranges; Ctrl+K on an open thread finds Archive, Snooze…, Move to…, Reply all and Remind me…, and "search: koos" runs a mail search. Everything is put back, since the seed is shared.
 */
import { expect, test } from '@playwright/test';
import { draftIds, putBack } from './compose-helpers';
import { openMail, openThread } from './mail-open';

test.describe.configure({ mode: 'serial' });
test.use({ viewport: { width: 1440, height: 900 } });

let keep = new Set<string>();
test.beforeEach(async ({ request }) => {
  keep = await draftIds(request);
});
test.afterEach(async ({ request }) => {
  await putBack(request, keep);
});

test('a reply opens with the quote folded, and Send later starts with an hour', async ({ page }) => {
  await openMail(page);
  await openThread(page, 'Play date');
  await page.keyboard.press('r');
  const body = page.getByTestId('compose-body');
  await expect(body).toBeFocused();
  await expect(body.locator('blockquote')).toHaveCount(0);
  await page.getByTestId('show-quote').click();
  await expect(body.locator('blockquote')).toContainText('Linde');
  await page.getByRole('button', { name: 'Send later' }).click();
  const items = page.getByRole('menu', { name: 'Send later' }).getByRole('menuitem');
  await expect(items.first()).toHaveText('In 1 hour');
  await page.keyboard.press('Escape');
  await page.getByTestId('inline-compose').getByRole('button', { name: /Discard/ }).click();
});

test('the search marks the matched words and has its date row', async ({ page }) => {
  await openMail(page);
  const field = page.getByRole('searchbox', { name: 'Search mail' });
  await field.fill('sports');
  await page.keyboard.press('Enter');
  await expect(page.getByTestId('search-hit').first()).toBeVisible();
  await expect(page.getByTestId('search-hit').first().locator('mark').first()).toBeVisible();
  await page.getByRole('button', { name: /^Filters/ }).click();
  await expect(page.getByRole('button', { name: /Received from/ })).toBeVisible();
  await page.getByRole('button', { name: 'Last 30 days' }).click();
  await expect(page).toHaveURL(/after=/);
});

test('Ctrl+K on an open thread offers its actions, and "search: koos" searches mail', async ({ page }) => {
  await openMail(page);
  // Play date ends with the household's own answer, so Remind me… is on offer.
  await openThread(page, 'Play date');
  await page.keyboard.press('Control+k');
  const box = page.getByRole('combobox', { name: /Search mail, events/ });
  for (const [typed, label] of [['archive', 'Archive'], ['snooze', 'Snooze…'], ['move', 'Move to…'], ['reply all', 'Reply all'], ['remind', 'Remind me…']] as const) {
    await box.fill(typed);
    await expect(page.getByRole('option', { name: new RegExp(`^${label}( [A-Z])?$`) })).toBeVisible();
  }
  await box.fill('move');
  await page.keyboard.press('Enter');
  await expect(page.getByTestId('move-menu')).toBeVisible();
  await page.keyboard.press('Escape');
  await page.keyboard.press('Control+k');
  await page.getByRole('combobox', { name: /Search mail, events/ }).fill('search: koos');
  await page.keyboard.press('Enter');
  await expect(page).toHaveURL(/q=koos/);
});
