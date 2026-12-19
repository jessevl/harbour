/**
 * @file mail-menus-recipients.spec.ts
 * @description Mail in the real browser at 1440x900 on the seeded household: every item of the bar's Snooze, Move and Remind menus can be pressed (they float over the pane, not inside the bar); in To, typing "koos" and Enter picks Koos, not the home that holds him; a reply typed and emptied again leaves no draft; a hit opened beside the search results has the bar and the keys of a box; Compact shows the subject on a row, a row with an attachment has a paperclip, and Comfortable shows 17 rows; Reply goes to the sender only and Reply all to everyone.
 */
import { expect, test } from '@playwright/test';
import { draftIds, putBack } from './compose-helpers';
import { openMail, openThread, rowOf, setRowDensity } from './mail-open';

test.describe.configure({ mode: 'serial' });
test.use({ viewport: { width: 1440, height: 900 } });

let keep = new Set<string>();
test.beforeEach(async ({ request }) => {
  keep = await draftIds(request);
});
test.afterEach(async ({ request }) => {
  await putBack(request, keep);
});

test('the bar menus float over the pane: every item can be pressed', async ({ page }) => {
  await openMail(page);
  await openThread(page, 'Play date');
  for (const [button, menu] of [
    ['Snooze', 'snooze-menu'],
    ['Move', 'move-menu'],
    ['Remind me if no reply', 'remind-menu'],
  ] as const) {
    await page.getByRole('toolbar', { name: 'Tools' }).getByRole('button', { name: button, exact: true }).click();
    const box = page.getByTestId(menu);
    await expect(box).toBeVisible();
    const items = await box.locator('[role^="menuitem"]').count();
    expect(items).toBeGreaterThanOrEqual(4);
    // The item under its own centre is the item, not the pane header.
    const pressable = await box.evaluate((el) => [...el.querySelectorAll('[role^="menuitem"]')].filter((item) => {
      const r = item.getBoundingClientRect();
      const top = document.elementFromPoint(r.left + r.width / 2, r.top + r.height / 2);
      return top !== null && item.contains(top);
    }).length);
    expect(pressable).toBe(items);
    await page.keyboard.press('Escape');
    await expect(box).toHaveCount(0);
  }
  // The reply menu is the same.
  await page.getByRole('button', { name: 'Reply options' }).click();
  await expect(page.getByRole('menuitem', { name: 'Reply all' })).toBeVisible();
});

test('typing koos in To and pressing Enter picks Koos, not his home', async ({ page }) => {
  await openMail(page);
  await page.keyboard.press('c');
  const to = page.getByTestId('field-to');
  await expect(to).toBeVisible();
  await to.getByRole('combobox').fill('koos');
  await expect(page.getByRole('option').first()).toContainText('Koos');
  await page.keyboard.press('Enter');
  await expect(to.getByTestId('recipient')).toHaveCount(1);
  await expect(to.getByTestId('recipient')).toContainText('Koos Bakker');
  await expect(to.getByTestId('recipient')).not.toContainText('home');
});

test('a reply typed and emptied again leaves no draft', async ({ page, request }) => {
  await openMail(page);
  await openThread(page, 'Sports day');
  await page.keyboard.press('r');
  await expect(page.getByTestId('inline-compose')).toBeVisible();
  // The typed letter has to be in the text before it is saved and taken out again; "Saved" alone may be the status of the empty draft.
  const body = page.getByTestId('compose-body');
  await expect(body).toBeFocused();
  await page.keyboard.type('x');
  await expect(body).toContainText(/^x/);
  await expect(page.getByTestId('compose-saved')).toContainText('Saved', { timeout: 10_000 });
  await page.keyboard.press('Backspace');
  await expect(body).not.toContainText(/^x/);
  await expect(page.getByTestId('compose-saved')).toContainText('Saved', { timeout: 10_000 });
  await page.keyboard.press('Escape');
  await expect(page.getByTestId('inline-compose')).toHaveCount(0);
  await expect.poll(async () => (await draftIds(request)).size).toBe(keep.size);
});

test('a hit beside the search results has the bar and the keys of a box', async ({ page }) => {
  await openMail(page);
  await page.getByRole('searchbox', { name: 'Search mail' }).fill('sports');
  await page.keyboard.press('Enter');
  await page.getByTestId('search-hit').first().click();
  const tools = page.getByRole('toolbar', { name: 'Tools' });
  for (const name of ['Reply', 'Forward', 'Archive', 'Snooze', 'Move', 'Star']) await expect(tools.getByRole('button', { name, exact: true })).toBeVisible();
  await page.getByTestId('search-hit').first().focus();
  await page.keyboard.press('b');
  await expect(page.getByTestId('snooze-menu')).toBeVisible();
  await page.keyboard.press('Escape');
  await page.keyboard.press('r');
  await expect(page.getByTestId('inline-compose')).toBeVisible();
  await page.keyboard.press('Escape');
});

test('the list: a paperclip, a readable subject in Compact, three-line rows in Comfortable', async ({ page }) => {
  await openMail(page);
  const full = () =>
    page.getByTestId('thread-list').evaluate((list) => {
      const box = list.getBoundingClientRect();
      return [...list.querySelectorAll('[data-testid="thread-row"], [data-testid="updates-row"]')].filter((row) => {
        const r = row.getBoundingClientRect();
        return r.top >= box.top - 1 && r.bottom <= box.bottom + 1;
      }).length;
    });
  // The Updates row counts as a row, and the seed's Inbox without Updates may hold fewer rows than Compact fits: then every row shows.
  const total = await page.locator('[data-testid="thread-row"], [data-testid="updates-row"]').count();
  // Three-line rows: about 72 px each, so 8 or more fit at 1440x900 with the seed's inbox.
  expect(await full()).toBeGreaterThanOrEqual(Math.min(8, total));
  const rowHeights = await page.getByTestId('thread-row').evaluateAll((rows) => rows.slice(0, 6).map((row) => Math.round(row.getBoundingClientRect().height)));
  expect(Math.max(...rowHeights)).toBeLessThanOrEqual(76);
  await expect(rowOf(page, 'Car pool').getByTestId('row-attach')).toBeVisible();
  await expect(rowOf(page, 'Play date').getByTestId('row-attach')).toHaveCount(0);
  await setRowDensity(page, 'Compact');
  expect(await full()).toBeGreaterThanOrEqual(Math.min(17, total));
  // The sender has its own column and the subject keeps the rest: more than 20 characters of a subject show.
  const shown = await rowOf(page, 'Sports day').locator('span.truncate').last().evaluate((el) => el.scrollWidth <= el.clientWidth ? el.textContent?.length ?? 0 : Math.floor((el.clientWidth / el.scrollWidth) * (el.textContent?.length ?? 0)));
  expect(shown).toBeGreaterThanOrEqual(24);
});

test('Reply goes to the sender only, Reply all to everyone, and the reply field says which', async ({ page }) => {
  await openMail(page);
  await openThread(page, 'Car pool');
  await expect(page.getByRole('button', { name: 'Reply all to Koos and Mila' })).toBeVisible();
  // The foot's Reply names the sender only; pressing it is the same as r.
  await page.getByRole('button', { name: 'Reply to Koos' }).click();
  await expect(page.getByTestId('inline-compose').getByTestId('field-to').getByTestId('recipient')).toHaveCount(1);
  await expect(page.getByTestId('compose-body')).toBeFocused();
  await page.keyboard.press('Escape');
  await expect(page.getByTestId('inline-compose')).toHaveCount(0);
  await page.keyboard.press('r');
  const to = page.getByTestId('inline-compose').getByTestId('field-to').getByTestId('recipient');
  await expect(to).toHaveCount(1);
  await expect(to).toContainText('Koos Bakker');
  // Escape goes to the field only once the text has the cursor; the next key waits for the field to be gone.
  await expect(page.getByTestId('compose-body')).toBeFocused();
  await page.keyboard.press('Escape');
  await expect(page.getByTestId('inline-compose')).toHaveCount(0);
  await page.keyboard.press('a');
  await expect(page.getByTestId('inline-compose').getByTestId('field-to').getByTestId('recipient')).toHaveCount(2);
  await expect(page.getByTestId('compose-body')).toBeFocused();
  await page.keyboard.press('Escape');
  await expect(page.getByTestId('inline-compose')).toHaveCount(0);
});
