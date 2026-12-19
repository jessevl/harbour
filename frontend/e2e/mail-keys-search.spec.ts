/**
 * @file mail-keys-search.spec.ts
 * @description Mail in the real browser on the seeded household: keys typed right after r reach the reply, not the list's shortcuts; z undoes an archive; a reply opened and left leaves no draft and a reply to Mila is addressed to her; search follows the typing and j, k, Enter and Escape drive its hits, with the filters behind a button; Compact shows 17 or more threads and Comfortable 9 or more at 1440x900; on a phone a reply opens with its quote folded and the tab bar gone, and a photo lands in the text at the caret.
 */
import { expect, test } from '@playwright/test';
import { draftIds, putBack } from './compose-helpers';
import { openMail, openThread, openUpdates, rowOf, setRowDensity } from './mail-open';

test.describe.configure({ mode: 'serial' });
test.use({ viewport: { width: 1440, height: 900 } });

let keep = new Set<string>();
test.beforeEach(async ({ request }) => {
  keep = await draftIds(request);
});
test.afterEach(async ({ request }) => {
  await putBack(request, keep);
});

test('keys typed right after r go into the reply and do nothing to the list', async ({ page }) => {
  await openMail(page);
  const rows = await page.getByTestId('thread-row').count();
  await openThread(page, 'Play date');
  await page.keyboard.press('r');
  // No pause: this is the fast typist's "Hello", whose letters are also the keys that archive and trash threads.
  await page.keyboard.type('Hello e# there');
  await expect(page.getByTestId('inline-compose')).toBeVisible();
  await expect(page.getByTestId('compose-body')).toContainText('Hello e# there');
  expect(await page.getByTestId('thread-row').count()).toBe(rows);
  await expect(page.getByTestId('toast')).toHaveCount(0);
});

test('z undoes an archive, as the toast does, and the sheet lists it', async ({ page }) => {
  await openMail(page);
  const before = await page.getByTestId('thread-row').count();
  await openThread(page, 'Sports day');
  await page.keyboard.press('e');
  await expect(page.getByTestId('toast')).toContainText('Archived');
  await expect.poll(() => page.getByTestId('thread-row').count()).toBe(before - 1);
  await page.keyboard.press('z');
  await expect.poll(() => page.getByTestId('thread-row').count()).toBe(before);
  await expect(page.getByTestId('toast')).toHaveCount(0);
  await page.keyboard.press('?');
  await expect(page.getByText('Undo the last action', { exact: false })).toBeVisible();
});

test('a reply opened and left leaves no draft; a reply to Mila has her in To', async ({ page, request }) => {
  await openMail(page);
  await openThread(page, 'dentist');
  await page.getByRole('button', { name: /^Reply( all)? to / }).first().click();
  await expect(page.getByTestId('inline-compose')).toBeVisible();
  await expect(page.getByTestId('field-to').getByTestId('recipient')).toContainText('Mila');
  // Escape goes to the field only once the text has the cursor (the draft is made first).
  await expect(page.getByTestId('compose-body')).toBeFocused();
  await page.keyboard.press('Escape');
  await expect(page.getByTestId('inline-compose')).toHaveCount(0);
  await expect.poll(async () => (await draftIds(request)).size).toBe(keep.size);
  await page.getByTestId('pane').getByRole('link', { name: /^Drafts/ }).click();
  await expect(page.getByTestId('draft-row')).toHaveCount(keep.size);
});

test('search follows the typing, j and k move through the hits, Enter opens, Escape returns to the field', async ({ page }) => {
  await openMail(page);
  const field = page.getByRole('searchbox', { name: 'Search mail' });
  await field.click();
  await field.pressSequentially('rozenhoek');
  // No Enter: the results come by themselves.
  const hits = page.getByTestId('search-hit');
  await expect(hits.first()).toBeVisible({ timeout: 10_000 });
  await expect(page).toHaveURL(/q=rozenhoek/);
  // The filters are folded away: the first hit is right under the field.
  expect((await hits.first().boundingBox())?.y ?? 999).toBeLessThan(260);
  await expect(page.getByRole('button', { name: 'Has attachment' })).toHaveCount(0);
  await page.getByRole('button', { name: /^Filters/ }).click();
  await expect(page.getByRole('button', { name: 'Has attachment' })).toBeVisible();
  await page.getByRole('button', { name: /^Filters/ }).click();

  await field.press('ArrowDown');
  await expect(hits.first()).toBeFocused();
  await page.keyboard.press('j');
  await expect(hits.nth(1)).toBeFocused();
  await page.keyboard.press('k');
  await expect(hits.first()).toBeFocused();
  await page.keyboard.press('Enter');
  await expect(page.getByTestId('thread-pane')).toBeVisible();
  await page.keyboard.press('Escape');
  await expect(field).toBeFocused();
});

test('Compact shows 17 or more rows and Comfortable 9 or more at 1440x900 (or every row the Inbox has)', async ({ page }) => {
  await openMail(page);
  // The Updates row is a row of the list; since Updates left the Inbox, the seed's Inbox may hold fewer rows than Compact fits, and then all of them show.
  const rows = page.locator('[data-testid="thread-row"], [data-testid="updates-row"]');
  const visible = async () => rows.evaluateAll((all) => all.filter((row) => row.getBoundingClientRect().bottom <= window.innerHeight).length);
  const total = await rows.count();
  await expect.poll(visible).toBeGreaterThanOrEqual(Math.min(9, total));
  await setRowDensity(page, 'Compact');
  await expect.poll(visible).toBeGreaterThanOrEqual(Math.min(17, total));
  const heights = await page.getByTestId('thread-row').evaluateAll((rows) => rows.slice(0, 12).map((row) => Math.round(row.getBoundingClientRect().height)));
  // One line each: the same height give or take a border.
  expect(Math.max(...heights) - Math.min(...heights)).toBeLessThanOrEqual(1);
  expect(Math.max(...heights)).toBeLessThanOrEqual(40);
});

test.describe('on a phone', () => {
  test.use({ viewport: { width: 390, height: 844 }, hasTouch: true });

  test('a reply opens with the quote folded and the tab bar gone, and a photo lands in the text', async ({ page }) => {
    await openMail(page);
    expect(await page.getByTestId('thread-row').evaluateAll((rows) => rows.filter((row) => row.getBoundingClientRect().bottom <= window.innerHeight - 70).length)).toBeGreaterThanOrEqual(5);
    await rowOf(page, 'Play date').click();
    await page.getByRole('button', { name: 'Reply' }).first().click();
    await expect(page.getByTestId('compose')).toBeVisible();
    await expect(page.getByTestId('show-quote')).toBeVisible();
    await expect(page.getByTestId('compose-body')).not.toContainText('wrote:');
    await expect(page.getByTestId('phone-tabs')).toBeHidden();
    await expect(page.getByRole('button', { name: 'Photo', exact: true })).toBeVisible();
    await page.getByTestId('compose-body').focus();
    await page.keyboard.type('Here is the photo');
    const png = Buffer.from('iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8BQDwAEhQGAhKmMIQAAAABJRU5ErkJggg==', 'base64');
    await page.getByTestId('photo-input').setInputFiles({ name: 'photo.png', mimeType: 'image/png', buffer: png });
    const picture = page.getByTestId('compose-picture');
    await expect(picture).toBeVisible();
    // In the text, under the words, and above the buttons: not below Send.
    const send = await page.getByRole('button', { name: 'Send', exact: true }).boundingBox();
    const at = await picture.boundingBox();
    expect(at && send && at.y < send.y).toBe(true);
    await page.getByTestId('show-quote').click();
    await expect(page.getByTestId('compose-body')).toContainText('wrote:');
  });

  test('the controls of a thread and of a reply are 44 px tall', async ({ page }) => {
    await openMail(page);
    const small = () =>
      page.evaluate(() => {
        const out: string[] = [];
        const controls = document.querySelectorAll<HTMLElement>('header button, main button, main a[href], main input:not([type=hidden]):not(.sr-only), [role=toolbar] button, [role=combobox], article button');
        for (const element of controls) {
          const box = element.getBoundingClientRect();
          if (box.width === 0 || box.height === 0 || element.closest('[hidden], [aria-hidden=true]') || element.matches('.sr-only, [type=checkbox], p a')) continue;
          if (box.width < 43.5 || box.height < 43.5) out.push(`${element.tagName.toLowerCase()} "${(element.getAttribute('aria-label') ?? element.textContent ?? '').trim().slice(0, 30)}" ${Math.round(box.width)}x${Math.round(box.height)}`);
        }
        return out;
      });
    // The newsletter is under Updates.
    await openUpdates(page);
    await rowOf(page, 'Newsletter').click({ force: true });
    await expect(page.getByTestId('thread-subject')).toBeVisible();
    // Measured once the body is in: its pictures line holds a control (Show), which a read right after the subject could miss.
    await expect(page.getByTestId('image-bar')).toContainText('Show');
    expect(await small()).toEqual([]);
    await page.getByRole('button', { name: 'Reply' }).first().click();
    await expect(page.getByTestId('compose')).toBeVisible();
    expect(await small()).toEqual([]);
  });
});
