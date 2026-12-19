/**
 * @file mail-move-home.spec.ts
 * @description "Move to Home mailbox" on the seeded household: Jelle moves a thread of his own account (under Updates) from the docked bar, it leaves his account for his Trash, Mila finds it in the Home mailbox's Inbox (every Inbox thread, through the API), and the toast's Undo brings it back for Jelle and takes it from Mila. The row menu offers the same move. The move is undone at the end, since the seed is shared with the other specs.
 */
import { expect, test, type APIRequestContext } from '@playwright/test';
import { openMail, openThread, openUpdates, rowOf } from './mail-open';
import { TEST_USER, tokenFor } from './test-config';

test.describe.configure({ mode: 'serial' });
test.use({ viewport: { width: 1440, height: 920 } });

const MILA = { email: 'mila@harbour.test', password: TEST_USER.password };
const SUBJECT = 'Your parcel has shipped';

/** The subjects of a box as a person reads it through the API. */
async function subjectsIn(request: APIRequestContext, who: typeof TEST_USER, box: string): Promise<string[]> {
  const token = await tokenFor(request, who);
  const response = await request.get(`/api/mail/boxes/${box}?limit=200`, { headers: { Authorization: token } });
  expect(response.ok()).toBe(true);
  const body: unknown = await response.json();
  const threads = typeof body === 'object' && body !== null && 'threads' in body && Array.isArray(body.threads) ? body.threads : [];
  return threads.flatMap((t: unknown) => (typeof t === 'object' && t !== null && 'subject' in t && typeof t.subject === 'string' ? [t.subject] : []));
}

test('a thread moved to the Home mailbox leaves Jelle’s Inbox for his Trash, shows for Mila in the Home Inbox, and Undo puts it back', async ({ page, request }) => {
  await openMail(page);
  expect(await subjectsIn(request, MILA, 'inbox')).not.toContain(SUBJECT);
  await openUpdates(page);
  await openThread(page, SUBJECT);
  await page.getByRole('button', { name: 'Move to Home mailbox' }).click();
  await expect(page.getByText('Moved to the Home mailbox')).toBeVisible();
  // Jelle reads the Home mailbox too, so the thread stays in his Inbox's Updates, now as the Home copy.

  await expect.poll(() => subjectsIn(request, TEST_USER, 'trash')).toContain(SUBJECT);
  await expect.poll(() => subjectsIn(request, MILA, 'inbox'), { timeout: 20_000 }).toContain(SUBJECT);

  await page.getByRole('button', { name: 'Undo' }).click();
  await expect(rowOf(page, SUBJECT)).toBeVisible();
  await expect.poll(() => subjectsIn(request, MILA, 'inbox'), { timeout: 20_000 }).not.toContain(SUBJECT);
  await expect.poll(() => subjectsIn(request, TEST_USER, 'trash')).not.toContain(SUBJECT);
});

test('the row menu offers it for a thread of Jelle’s account', async ({ page }) => {
  await openMail(page);
  await openUpdates(page);
  await rowOf(page, SUBJECT).click({ button: 'right' });
  await expect(page.getByRole('menuitem', { name: 'Move to Home mailbox' })).toBeVisible();
  await page.keyboard.press('Escape');
});
