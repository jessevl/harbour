/**
 * @file mail-model.spec.ts
 * @description The simpler mail model on the seeded household: one Inbox, with Mila's mail in it and the automated mail folded into one quiet Updates row that opens Updates (and Back comes home); a newsletter moved to the Inbox with "Always for this sender" makes a rule that the Rules page lists beside the built-in one, and no Family rule is listed; a folder made in the pane takes a thread out of the Inbox, and the thread goes back and the folder is deleted; the star and read or unread on a row and in the thread, and the star at once on a slow provider and back on a refusal. Every change is put back, since the seed is shared with the other specs.
 */
import { expect, test } from '@playwright/test';
import { openMail, openThread, openUpdates, rowOf, setQuickActions } from './mail-open';

test.describe.configure({ mode: 'serial' });
test.use({ viewport: { width: 1440, height: 920 } });

test('one Inbox: mail from the household in it, the automated mail behind one quiet Updates row', async ({ page }) => {
  await openMail(page);
  await expect(page.getByRole('group', { name: 'Show in the Inbox' })).toHaveCount(0);
  await expect(rowOf(page, 'Can you take Tim to the dentist')).toBeVisible();
  await expect(rowOf(page, 'Your parcel has shipped')).toHaveCount(0);
  // One row stands for Updates: a link with who wrote and how many are new, quiet (no dot, no bold words); "N new" is the conversations' count badge since 8777407.
  const updates = page.getByTestId('updates-row');
  await expect(updates).toHaveAttribute('href', '/mail/updates');
  await expect(updates).toHaveAccessibleName(/^Updates .+ \d+ new$/);
  await expect(updates.locator('.font-semibold:not([data-testid="updates-new"])')).toHaveCount(0);
  await expect(updates.getByTestId('updates-new')).toHaveText(/^\d+ new$/);
  await openUpdates(page);
  await expect(rowOf(page, 'Your parcel has shipped')).toBeVisible();
  await expect(rowOf(page, 'Can you take Tim to the dentist')).toHaveCount(0);
  await expect(page.getByTestId('pane').getByRole('link', { name: /^Inbox/ }).first()).toHaveAttribute('aria-current', 'page');
  // Updates is quiet: no bold.
  await expect(rowOf(page, 'Your parcel has shipped').locator('span.text-sm.font-semibold')).toHaveCount(0);
  await page.getByRole('link', { name: 'Back to the Inbox' }).click();
  await expect(page).toHaveURL(/\/mail\/inbox$/);
  await expect(rowOf(page, 'Can you take Tim to the dentist')).toBeVisible();
});

test('moving a newsletter to the Inbox with "Always for this sender" makes a rule beside the built-in one', async ({ page }) => {
  await openMail(page);
  await openUpdates(page);
  await openThread(page, 'Parkland youth news');
  await page.getByRole('button', { name: 'Move', exact: true }).click();
  await page.getByRole('checkbox', { name: 'Always for this sender' }).check();
  await page.getByRole('menuitemradio', { name: /^Inbox/ }).click();
  await expect(rowOf(page, 'Parkland youth news')).toHaveCount(0);
  await page.getByRole('link', { name: 'Back to the Inbox' }).click();
  await expect(rowOf(page, 'Parkland youth news')).toBeVisible();

  await page.getByTestId('pane').getByRole('link', { name: 'Rules', exact: true }).click();
  const yours = page.getByRole('region', { name: 'Your rules' });
  await expect(yours.getByTestId('rule').filter({ hasText: 'Automated and bulk mail' })).toContainText('Built-in');
  await expect(yours.getByTestId('rule').filter({ hasText: 'Family senders' })).toHaveCount(0);
  const made = yours.getByTestId('rule').filter({ hasText: 'jeugd@vvparkland.example' });
  await expect(made).toContainText('→ Inbox');
  await expect(made.getByRole('button', { name: /^Delete/ })).toBeVisible();
  await expect(yours.getByTestId('rule').filter({ hasText: 'Automated and bulk mail' }).getByRole('button', { name: /^Delete/ })).toHaveCount(0);

  // Put the seed back: delete the rule, and move the newsletter back to Updates by hand.
  await made.getByRole('button', { name: /^Delete/ }).click();
  await expect(made).toHaveCount(0);
  await page.getByTestId('pane').getByRole('link', { name: /^Inbox/ }).first().click();
  await openThread(page, 'Parkland youth news');
  await page.getByRole('button', { name: 'Move', exact: true }).click();
  await page.getByRole('menuitemradio', { name: /^Updates/ }).click();
  await expect(rowOf(page, 'Parkland youth news')).toHaveCount(0);
  await openUpdates(page);
  await expect(rowOf(page, 'Parkland youth news')).toBeVisible();
});

test('a folder made in the pane takes a thread out of the Inbox; the thread goes back and the folder is deleted', async ({ page }) => {
  await openMail(page);
  const pane = page.getByTestId('pane');
  await pane.getByRole('button', { name: /^Jelle/ }).click();
  await pane.getByRole('button', { name: 'New folder' }).click();
  await pane.getByRole('textbox', { name: 'Name of the new folder' }).fill('Kept for later');
  await pane.getByRole('button', { name: 'Make' }).click();
  const folderLink = pane.getByRole('link', { name: /^Kept for later/ });
  await expect(folderLink).toBeVisible();

  await openUpdates(page);
  await openThread(page, 'Your parcel has shipped');
  await page.getByRole('button', { name: 'Move', exact: true }).click();
  await page.getByRole('menuitem', { name: 'Kept for later' }).click();
  await expect(page.getByText('Moved to Kept for later')).toBeVisible();
  await expect(rowOf(page, 'Your parcel has shipped')).toHaveCount(0);

  await folderLink.click();
  await expect(page.getByTestId('folder-head')).toContainText('Kept for later');
  await expect(rowOf(page, 'Your parcel has shipped')).toBeVisible();

  // Put the seed back: the thread to the Inbox, then the folder away.
  await openThread(page, 'Your parcel has shipped');
  // The bar's button: the open row's quick actions may offer the same move.
  await page.getByRole('toolbar', { name: 'Tools' }).getByRole('button', { name: 'Back to Inbox' }).click();
  await expect(rowOf(page, 'Your parcel has shipped')).toHaveCount(0);
  await page.getByTestId('folder-head').getByRole('button', { name: 'Delete' }).click();
  await page.getByRole('button', { name: 'Delete the folder' }).click();
  await expect(page).toHaveURL(/\/mail\/inbox$/);
  await expect(folderLink).toHaveCount(0);
  await openUpdates(page);
  await expect(rowOf(page, 'Your parcel has shipped')).toBeVisible();
});

test.describe('with the star among the quick actions', () => {
  // The star is not a default quick action: these choose it (on the person, so the shared backend gets the defaults back).
  test.beforeEach(async ({ page }) => {
    await openMail(page);
    await setQuickActions(page, { hover: ['star', 'read', 'archive'], swipeRight: 'read', swipeLeft: 'archive' });
    await rowOf(page, 'Idris turns 8!').hover();
    await expect(rowOf(page, 'Idris turns 8!').getByRole('button', { name: 'Star' })).toBeVisible();
  });
  test.afterEach(async ({ page }) => setQuickActions(page, null));

test('the star and read or unread on a row and in the thread', async ({ page }) => {
  const row = rowOf(page, 'Idris turns 8!');
  const star = row.getByRole('button', { name: 'Star' });
  await star.click();
  await expect(star).toHaveAttribute('aria-pressed', 'true');
  await star.click();
  await expect(star).toHaveAttribute('aria-pressed', 'false');
  await openThread(page, 'Idris turns 8!');
  // Opening the thread reads it; the bar's Unread toggle shows that before it is pressed.
  const unread = page.getByRole('toolbar', { name: 'Tools' }).getByRole('button', { name: 'Unread', exact: true });
  await expect(unread).toHaveAttribute('aria-pressed', 'false');
  await unread.click();
  await expect(unread).toHaveAttribute('aria-pressed', 'true');
  // The open thread's row has its quick actions too.
  await row.hover();
  await expect(row.getByRole('group', { name: /^Quick actions/ })).toBeVisible();
  await page.getByTestId('pane').getByRole('link', { name: /^Inbox/ }).first().click();
  await expect(page.getByTestId('thread-pane')).toHaveCount(0);
  await row.hover();
  await expect(row.getByRole('button', { name: 'Mark as read' })).toBeVisible();
  await row.getByRole('button', { name: 'Mark as read' }).click();
  await expect(row.getByRole('button', { name: 'Mark as unread' })).toBeVisible();
});

test('the star shows at once on a slow provider, and comes off again with words when the provider refuses', async ({ page }) => {
  const row = rowOf(page, 'Idris turns 8!');
  const star = row.getByRole('button', { name: 'Star' });
  let release: () => void = () => undefined;
  const held = new Promise<void>((resolve) => (release = resolve));
  await page.route('**/api/mail/threads/*/flags', async (route) => {
    await held;
    await route.continue();
  });
  await star.click();
  // The provider has not answered yet: the row is already starred.
  await expect(star).toHaveAttribute('aria-pressed', 'true');
  const answered = page.waitForResponse('**/api/mail/threads/*/flags');
  release();
  await answered;
  await expect(star).toHaveAttribute('aria-pressed', 'true');
  await page.unroute('**/api/mail/threads/*/flags');

  await page.route('**/api/mail/threads/*/flags', (route) => route.fulfill({ status: 502, contentType: 'application/json', body: JSON.stringify({ status: 502, message: 'The mail provider did not do that.', data: {} }) }));
  await star.click();
  await expect(page.getByText('Your mail provider did not take that change.')).toBeVisible();
  await expect(star).toHaveAttribute('aria-pressed', 'true');
  await page.unroute('**/api/mail/threads/*/flags');

  // Put the seed back.
  await star.click();
  await expect(star).toHaveAttribute('aria-pressed', 'false');
});
});
