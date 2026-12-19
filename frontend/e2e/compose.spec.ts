/**
 * @file compose.spec.ts
 * @description Writing mail on the seeded household: a reply to Wil goes to "The de Vries home · Wil, Silke" from Jelle's account, a draft is saved and is there after a reload and in Drafts, a file is attached, a time Jelle is free is inserted, Send says "Sent to Wil and Silke" with Undo (Undo reopens the draft), sending again goes out, Cmd+Enter sends, Send later (tomorrow 07:30, on the real clock) puts "1 scheduled for …07:30" in the status line and in Scheduled, and `/mail?draft=<id>` opens a prepared draft. An event with guests asks "Tell the 1 person?" before it is deleted. Everything is put back, since the seed is shared. When HARBOUR_SHOTS names a folder the pages are also written there for comparison with the seed.
 */
import { expect, test, type Page } from '@playwright/test';
import { auth, draftIds, putBack, reloadUnpinned, reopenDraft, serious, startReply, TEXT_LINES, toTheHome, typeBody } from './compose-helpers';
import { openMail, type Theme } from './mail-open';
import { openSignedIn } from './test-config';

test.describe.configure({ mode: 'serial' });
test.use({ viewport: { width: 1440, height: 920 } });

const SHOTS = process.env.HARBOUR_SHOTS ?? '';
let keep = new Set<string>();

test.beforeEach(async ({ request }) => {
  keep = await draftIds(request);
});
test.afterEach(async ({ request }) => {
  await putBack(request, keep);
});

async function shot(page: Page, name: string): Promise<void> {
  if (SHOTS) await page.screenshot({ path: `${SHOTS}/${name}.png` });
}

test('a reply to Wil goes to the de Vries home; a draft survives a reload', async ({ page }) => {
  await openMail(page);
  await startReply(page);
  await expect(page.getByTestId('field-to').getByTestId('recipient')).toContainText('Wil de Vries');
  await page.getByRole('button', { name: 'Details' }).click();
  await expect(page.getByRole('textbox', { name: 'Subject' })).toHaveValue('Re: Play date Saturday?');
  // From is Jelle's account, the Home mailbox is the other choice.
  await expect(page.getByTestId('compose').getByRole('combobox', { name: 'From' })).toContainText('jelle@harbour.test');

  await toTheHome(page);
  await typeBody(page, TEXT_LINES);

  await expect(page.getByTestId('compose-saved')).toContainText('Saved', { timeout: 10_000 });
  await shot(page, 'compose-1440-light');

  // The draft is saved to the account and listed under Drafts; after a reload it opens from there, in the window, with its recipients and text.
  await reloadUnpinned(page);
  await page.getByTestId('pane').getByRole('link', { name: /^Drafts [0-9]/ }).click();
  await expect(page.getByTestId('draft-row').filter({ hasText: 'Play date Saturday?' })).toContainText('Wil and Silke');
  await reopenDraft(page);
  await expect(page.getByTestId('field-to').getByTestId('recipient')).toContainText('The de Vries home');
  await expect(page.getByTestId('compose-body')).toContainText('Saturday works! Nina can come at 14:00');
});

test('attach a file and insert a time Jelle is free', async ({ page }) => {
  await openMail(page);
  await startReply(page);
  await typeBody(page, ['Hi Wil,', '']);
  await page.getByTestId('attach-input').setInputFiles({ name: 'map.pdf', mimeType: 'application/pdf', buffer: Buffer.from('%PDF-1.4 a map for the play date') });
  await expect(page.getByTestId('compose-attachment')).toContainText('map.pdf');
  await page.getByRole('button', { name: /Free times/ }).click();
  await expect(page.getByTestId('free-preview')).toContainText(/I.m free on/, { timeout: 10_000 });
  await page.getByRole('button', { name: 'Insert', exact: true }).click();
  await expect(page.getByTestId('compose-body')).toContainText(/I.m free on/, { timeout: 10_000 });
  // The attachment is the draft's: it is still there after the draft is opened again.
  await expect(page.getByTestId('compose-saved')).toContainText('Saved', { timeout: 10_000 });
  await reloadUnpinned(page);
  await reopenDraft(page);
  await expect(page.getByTestId('compose-attachment')).toContainText('map.pdf');
});

test('Send shows "Sent to Wil and Silke" with Undo; Undo reopens the draft; sending again lets it go', async ({ page }) => {
  await openMail(page);
  await startReply(page);
  await toTheHome(page);
  await typeBody(page, TEXT_LINES);

  await page.getByRole('button', { name: 'Send', exact: true }).click();
  const toast = page.getByTestId('toast');
  await expect(toast).toContainText('Sent to Wil and Silke');
  await shot(page, 'compose-sent-toast');
  await toast.getByRole('button', { name: 'Undo' }).click();
  // Undo within 10 s stops the send, and the draft opens again with what was written.
  await expect(page.getByTestId('compose')).toBeVisible();
  await expect(page.getByTestId('compose-body')).toContainText('Saturday works!');
  await expect(page.getByTestId('field-to').getByTestId('recipient')).toContainText('The de Vries home');

  // Sending again and letting the toast pass sends it for good.
  await page.getByRole('button', { name: 'Send', exact: true }).click();
  await expect(toast).toContainText('Sent to Wil and Silke');
  await expect(toast).toBeHidden({ timeout: 15_000 });
});

test('Cmd+Enter sends, and a mail with no one to go to says so', async ({ page }) => {
  await openMail(page);
  await startReply(page);
  const to = page.getByTestId('field-to');
  for (const remove of await to.getByRole('button', { name: /^Remove / }).all()) await remove.click();
  await typeBody(page, ['Hello']);
  await page.keyboard.press('Control+Enter');
  await expect(page.getByTestId('send-error')).toBeVisible();
  await to.getByRole('combobox').fill('wil@example.org');
  await to.getByRole('combobox').press('Enter');
  await expect(to.getByTestId('recipient')).toContainText('wil@example.org');
  await page.getByTestId('compose-body').click();
  await page.keyboard.press('Control+Enter');
  await expect(page.getByTestId('toast')).toContainText('Sent to wil@example.org');
  await page.getByTestId('toast').getByRole('button', { name: 'Undo' }).click();
  await expect(page.getByTestId('compose')).toBeVisible();
});

test('Send later schedules for tomorrow 07:30, shows in the status line and in Scheduled', async ({ page }) => {
  // The server checks a Send later time against the real clock (a minute to a year ahead), so this test does not pin the page's clock to the seed's Monday: a pinned Monday is in the past once the real date has passed it.
  await openMail(page, 'light', { pin: false });
  await startReply(page);
  await typeBody(page, ['Hi Wil, see you then.']);
  await page.getByRole('button', { name: 'Send later' }).click();
  await page.getByRole('menuitem', { name: 'Tomorrow 07:30' }).click();
  await expect(page.getByTestId('toast')).toContainText(/Scheduled for .*07:30/);
  await page.getByTestId('pane').getByRole('link', { name: /^Scheduled/ }).click();
  // The status line is under the lists of Mail (not under a search the reply was started from).
  await expect(page.getByTestId('mail-status')).toContainText(/1 scheduled for .*07:30/);
  const row = page.getByTestId('scheduled-row');
  await expect(row).toHaveCount(1);
  await expect(row).toContainText(/Sends .*07:30/);
  await expect(row).toContainText('Play date Saturday?');
  await shot(page, 'compose-scheduled');
});

test('a prepared draft opens from /mail?draft=<id>, as the sick sheet links to it', async ({ page, request }) => {
  const made = await request.post('/api/mail/drafts', { headers: await auth(request), data: { kind: 'new' } });
  expect(made.status()).toBe(201);
  const { id } = (await made.json()) as { id: string };
  await openSignedIn(page, `/mail?draft=${id}`);
  await expect(page).toHaveURL(new RegExp(`/mail/compose/${id}$`));
  await expect(page.getByTestId('compose')).toBeVisible();
  await expect(page.getByRole('textbox', { name: 'Subject' })).toBeVisible();
});

test('a draft that is not there says so', async ({ page }) => {
  await openSignedIn(page, '/mail/compose/doesnotexist1');
  await expect(page.getByTestId('draft-missing')).toBeVisible();
});

for (const theme of ['light', 'dark'] as const satisfies readonly Theme[]) {
  test(`compose has no serious axe problems at 1440 and 375 (${theme})`, async ({ page }) => {
    await openMail(page, theme);
    await startReply(page);
    await typeBody(page, TEXT_LINES);
    expect(await serious(page)).toEqual([]);
    if (theme === 'dark') await shot(page, 'compose-1440-dark');
    await page.setViewportSize({ width: 375, height: 812 });
    await expect(page.getByTestId('compose')).toBeVisible();
    expect(await serious(page)).toEqual([]);
    await shot(page, `compose-375-${theme}`);
  });
}

test('Drafts and Scheduled have no serious axe problems', async ({ page }) => {
  await openMail(page);
  for (const name of ['Drafts', 'Scheduled']) {
    await page.getByRole('region', { name: 'All accounts' }).getByRole('link', { name: new RegExp(`^${name}( \\d+)?$`) }).click();
    await expect(page.getByRole('heading', { name })).toBeVisible();
    expect(await serious(page)).toEqual([]);
  }
});
