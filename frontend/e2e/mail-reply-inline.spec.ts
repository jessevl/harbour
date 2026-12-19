/**
 * @file mail-reply-inline.spec.ts
 * @description Replying in place: Reply opens the reply as a card at the foot of the open thread, not on a page of its own (the URL stays on the thread); one To line with chips and the rest behind "Details"; Escape keeps the draft (it is in Drafts) and folds the card back to the reply field; Discard deletes the draft when its Undo toast ends; Send leaves the person on the thread with the Undo toast. Everything is put back, since the seed is shared.
 */
import { expect, test } from '@playwright/test';
import { auth, draftIds, putBack, startReply, TEXT_LINES, typeBody } from './compose-helpers';
import { openMail } from './mail-open';

test.use({ viewport: { width: 1440, height: 920 } });

let keep = new Set<string>();

test.beforeEach(async ({ request }) => {
  keep = await draftIds(request);
});
test.afterEach(async ({ request }) => {
  await putBack(request, keep);
});

test('a reply opens at the foot of the thread, with the details behind one press', async ({ page }) => {
  await openMail(page);
  await startReply(page);
  await expect(page).not.toHaveURL(/compose/);
  const card = page.getByTestId('inline-compose');
  await expect(page.getByTestId('thread-pane')).toContainText('Play date');
  await expect(card.getByTestId('field-to').getByTestId('recipient')).toContainText('Wil de Vries');
  await expect(card.getByRole('textbox', { name: 'Subject' })).toHaveCount(0);
  await card.getByRole('button', { name: 'Details' }).click();
  await expect(card.getByRole('textbox', { name: 'Subject' })).toHaveValue('Re: Play date Saturday?');
  await expect(card.getByRole('combobox', { name: 'From' })).toBeVisible();
  await expect(card.getByRole('toolbar', { name: 'Formatting' })).toBeVisible();
});

test('Escape keeps the draft and folds the card back to the reply field', async ({ page, request }) => {
  await openMail(page);
  await startReply(page);
  await typeBody(page, ['Hi Wil,']);
  await expect(page.getByTestId('compose-saved')).toContainText('Saved', { timeout: 10_000 });
  await page.keyboard.press('Escape');
  await expect(page.getByTestId('inline-compose')).toHaveCount(0);
  await expect(page.getByRole('button', { name: /^Reply( all)? to / }).first()).toBeVisible();
  const now = await draftIds(request);
  expect([...now].filter((id) => !keep.has(id))).toHaveLength(1);
  const drafts = (await (await request.get('/api/mail/drafts', { headers: await auth(request) })).json()) as Array<{ id: string; body: { text: string } }>;
  expect(drafts.find((d) => !keep.has(d.id))?.body.text).toContain('Hi Wil,');
});

test('Discard deletes the draft once its Undo toast ends', async ({ page, request }) => {
  await openMail(page);
  await startReply(page);
  await typeBody(page, ['Not this one']);
  await page.getByTestId('inline-compose').getByRole('button', { name: 'Discard draft' }).click();
  await expect(page.getByTestId('inline-compose')).toHaveCount(0);
  await expect(page.getByTestId('toast')).toContainText('Draft discarded');
  await expect.poll(async () => [...(await draftIds(request))].filter((id) => !keep.has(id)).length, { timeout: 20_000 }).toBe(0);
});

test('Send leaves the person on the thread, with Undo', async ({ page }) => {
  await openMail(page);
  await startReply(page);
  await typeBody(page, TEXT_LINES);
  await page.getByTestId('inline-compose').getByRole('button', { name: 'Send', exact: true }).click();
  await expect(page.getByTestId('toast')).toContainText('Sent to');
  await expect(page.getByTestId('inline-compose')).toHaveCount(0);
  await expect(page).not.toHaveURL(/compose/);
  await expect(page.getByTestId('thread-pane')).toBeVisible();
});
