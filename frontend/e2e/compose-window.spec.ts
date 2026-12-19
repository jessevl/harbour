/**
 * @file compose-window.spec.ts
 * @description The compose window: the New mail button opens one window over the current screen; it stays open when the person goes to the Calendar; Minimise (or Escape) folds it to its title bar, keeps what was written and gives the focus back to the button that opened it, Restore (or C) brings it back; the title follows the subject; a second New mail does not open a second window or make a second draft; Close keeps a draft with content (which opens again from Drafts) and discards an empty one; C opens the window from the Calendar; an inline reply minimises it and it comes back when the reply ends; Expand opens the draft on the compose page. Everything is put back, since the seed is shared.
 */
import { expect, test } from '@playwright/test';
import { draftIds, putBack, reopenDraft } from './compose-helpers';
import { openMail } from './mail-open';

test.use({ viewport: { width: 1440, height: 920 } });

let keep = new Set<string>();

test.beforeEach(async ({ request }) => {
  keep = await draftIds(request);
});
test.afterEach(async ({ request }) => {
  await putBack(request, keep);
});

test('a new mail opens in one window that stays while the person moves around the app', async ({ page }) => {
  await openMail(page);
  await page.getByRole('button', { name: 'Write a mail' }).click();
  const win = page.getByTestId('floating-window');
  await expect(win).toBeVisible();
  await expect(win).toContainText('New message');
  await expect(page.getByTestId('compose')).toHaveAttribute('data-variant', 'window');
  await expect(page).toHaveURL(/\/mail\/inbox/);

  await win.getByRole('textbox', { name: 'Subject' }).fill('Plan for Saturday');
  await expect(win.getByRole('heading', { name: 'Plan for Saturday' })).toBeVisible();

  // A second New mail does not make a second window or a second draft: it brings this one forward.
  await page.getByRole('button', { name: 'Write a mail' }).click();
  await expect(win).toHaveCount(1);
  await expect(win.getByRole('textbox', { name: 'Subject' })).toHaveValue('Plan for Saturday');

  await page.getByRole('link', { name: 'Calendar', exact: true }).first().click();
  await expect(page).toHaveURL(/\/calendar/);
  await expect(win).toBeVisible();
});

test('Minimise folds the window to its bar and keeps what was written; Close keeps the draft', async ({ page, request }) => {
  await openMail(page);
  await page.getByRole('button', { name: 'Write a mail' }).click();
  const win = page.getByTestId('floating-window');
  await win.getByTestId('compose-body').click();
  await page.keyboard.type('Half a thought');
  await expect(win.getByTestId('compose-saved')).toContainText('Saved', { timeout: 10_000 });

  await win.getByRole('button', { name: 'Minimise' }).click();
  await expect(win).toHaveAttribute('data-minimised', 'true');
  await expect(win.getByTestId('compose-body')).toBeHidden();
  expect((await win.boundingBox())?.height).toBeLessThan(60);
  await win.getByRole('button', { name: 'Restore' }).click();
  await expect(win).toHaveAttribute('data-minimised', 'false');
  await expect(win.getByTestId('compose-body')).toContainText('Half a thought');

  // Escape minimises too and gives the focus back to the button that opened the window; C brings it back.
  await win.getByTestId('compose-body').click();
  await page.keyboard.press('Escape');
  await expect(win).toHaveAttribute('data-minimised', 'true');
  await expect(page.getByRole('button', { name: 'Write a mail' })).toBeFocused();
  await page.keyboard.press('c');
  await expect(win).toHaveAttribute('data-minimised', 'false');

  await win.getByRole('button', { name: 'Close' }).click();
  await expect(win).toHaveCount(0);
  expect([...(await draftIds(request))].filter((id) => !keep.has(id))).toHaveLength(1);

  await reopenDraft(page);
  await expect(page.getByTestId('compose-body')).toContainText('Half a thought');
});

test('Expand opens the draft on the compose page and ends the window', async ({ page }) => {
  await openMail(page);
  await page.getByRole('button', { name: 'Write a mail' }).click();
  await page.getByTestId('floating-window').getByRole('button', { name: 'Expand' }).click();
  await expect(page).toHaveURL(/\/mail\/compose\//);
  await expect(page.getByTestId('compose')).toHaveAttribute('data-variant', 'page');
  await expect(page.getByTestId('floating-window')).toHaveCount(0);
});

test('an empty new mail is never kept: not in Drafts while open, nothing after closing', async ({ page, request }) => {
  await openMail(page);
  await page.getByRole('button', { name: 'Write a mail' }).click();
  const win = page.getByTestId('floating-window');
  await expect(win.getByTestId('compose-body')).toBeVisible();
  // Untouched, the mail is not in Drafts (nor at the provider) while it is open, and closing it leaves nothing.
  expect([...(await draftIds(request))].filter((id) => !keep.has(id))).toHaveLength(0);
  await win.getByRole('button', { name: 'Close' }).click();
  await expect(win).toHaveCount(0);
  await expect.poll(async () => [...(await draftIds(request))].filter((id) => !keep.has(id)).length).toBe(0);
});

test('C opens the window from the Calendar', async ({ page }) => {
  await openMail(page);
  await page.getByRole('link', { name: 'Calendar', exact: true }).first().click();
  await expect(page).toHaveURL(/\/calendar/);
  await page.locator('body').click({ position: { x: 5, y: 5 } });
  await page.keyboard.press('c');
  await expect(page.getByTestId('floating-window')).toBeVisible();
  await expect(page).toHaveURL(/\/calendar/);
});

test('a reply written inline minimises the open window, which comes back after it', async ({ page }) => {
  await openMail(page);
  await page.getByRole('searchbox', { name: 'Search mail' }).fill('Play date');
  await page.keyboard.press('Enter');
  await page.getByRole('region', { name: 'Search results' }).getByRole('button', { name: /Play date Saturday/ }).first().click();
  await expect(page.getByTestId('thread-subject')).toContainText('Play date');
  await page.getByRole('button', { name: 'Write a mail' }).click();
  const win = page.getByTestId('floating-window');
  await win.getByTestId('compose-body').click();
  await page.keyboard.type('Keep this');
  // The window covers the foot of the thread, so the click goes to the reply field directly.
  await page.getByRole('button', { name: /^Reply( all)? to / }).first().dispatchEvent('click');
  await expect(page.getByTestId('inline-compose')).toBeVisible();
  await expect(win).toHaveAttribute('data-minimised', 'true');
  await page.getByTestId('inline-compose').getByRole('button', { name: 'Discard draft' }).click();
  await expect(page.getByTestId('inline-compose')).toHaveCount(0);
  // The window comes back by itself when the reply ends.
  await expect(win).toHaveAttribute('data-minimised', 'false');
  await expect(win.getByTestId('compose-body')).toContainText('Keep this');
});
