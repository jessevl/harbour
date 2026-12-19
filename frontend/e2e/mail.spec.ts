/**
 * @file mail.spec.ts
 * @description Mail on the seeded household: the Inbox of All accounts lists Jelle's mail and the Home mailbox's together, and the pane opens one account’s folders at a time under it (the chips, rules, folders and stars are in mail-model.spec.ts); the sports day letter opens in Literata with its findings, what to bring is added to the event and undone, and Add to Drift copies the text ("Copied for Drift"); the birthday party and the study day are added to the calendar and undone; the party's line under the thread's header opens it in the calendar, and its origin line leads back to the thread; E archives with an Undo toast and the next thread opens; the seed's car pool thread folds to lines with "Show 1 more message" and its Update rows accept and undo; remote images stay blocked until the sender is allowed; search finds the letter; Settings › Mail accounts finds the settings of mila@harbour.test and signs in; the phone's Mail tab at 375 px. Every change is put back, since the seed is shared with the other specs.
 */
import AxeBuilder from '@axe-core/playwright';
import { expect, test, type APIRequestContext, type Page } from '@playwright/test';
import { finding, openMail, openThread, openUpdates, rowOf, type Theme } from './mail-open';
import { adminToken, TEST_USER } from './test-config';

test.describe.configure({ mode: 'serial' });
test.use({ viewport: { width: 1440, height: 920 } });

const WEEK = '/api/calendar/range?from=2026-11-09&to=2026-11-23&tz=Europe/Amsterdam';

async function headers(request: APIRequestContext) {
  return { Authorization: await adminToken(request) };
}

/** The summaries the calendar holds for the two seeded weeks, read through the API. */
async function calendar(request: APIRequestContext): Promise<{ summaries: string[] }> {
  const body: { instances: Array<{ summary: string }> } = await (await request.get(WEEK, { headers: await headers(request) })).json();
  return { summaries: body.instances.map((i) => i.summary) };
}

/** How many events called Party the calendar holds in the two weeks. */
async function parties(request: APIRequestContext): Promise<number> {
  return (await calendar(request)).summaries.filter((name) => name === 'Party').length;
}

async function serious(page: Page): Promise<string[]> {
  await page.evaluate(() => document.fonts.ready);
  const results = await new AxeBuilder({ page }).analyze();
  return results.violations.filter((v) => v.impact === 'serious' || v.impact === 'critical').map((v) => `${v.id}: ${v.help} (${v.nodes.map((n) => n.target.join(' ')).join('; ')})`);
}

test('the Inbox lists Jelle’s mail and the Home mailbox’s together, and the pane opens one account’s folders at a time under it', async ({ page }) => {
  await openMail(page);
  await expect(page).toHaveURL(/\/mail\/inbox$/);
  for (const subject of ['Sports day on Friday 13 November', 'Car pool for football, Wednesdays', 'Idris turns 8!', 'Can you take Tim to the dentist on Tuesday?', 'Study day on Friday 20 November']) {
    await expect(rowOf(page, subject)).toBeVisible();
  }
  // The Home mailbox's threads sit in the same Inbox.
  for (const subject of ['Holiday care: sign up before 20 November', 'Does the new waste calendar reach you?']) await expect(rowOf(page, subject)).toBeVisible();
  // The pane: All accounts (labelled so) with its boxes, the accounts, and the folders of the picked one.
  const pane = page.getByTestId('pane');
  await expect(pane.getByRole('heading', { name: 'All accounts' })).toBeVisible();
  for (const box of ['Inbox', 'Drafts', 'Scheduled', 'Sent', 'Archive', 'Spam', 'Trash']) await expect(pane.getByRole('region', { name: 'All accounts' }).getByRole('link', { name: new RegExp(`^${box}`) })).toBeVisible();
  for (const gone of ['Needs you', 'Done']) await expect(pane.getByRole('link', { name: gone, exact: true })).toHaveCount(0);
  await expect(pane.getByRole('button', { name: /Home mailbox/ })).toContainText('shared');
  // An account opens in place, one at a time: Jelle’s folders under Jelle, then the Home mailbox’s under it.
  await expect(pane.getByRole('list', { name: /^Folders of/ })).toHaveCount(0);
  await pane.getByRole('button', { name: /^Jelle/ }).click();
  await expect(pane.getByRole('list', { name: 'Folders of Jelle' }).getByRole('link', { name: /^Inbox/ })).toBeVisible();
  await pane.getByRole('button', { name: /Home mailbox/ }).click();
  await expect(pane.getByRole('list', { name: 'Folders of Home mailbox' })).toBeVisible();
  await expect(pane.getByRole('list', { name: 'Folders of Jelle' })).toHaveCount(0);
  // No Needs you anywhere: the list just ends.
  await expect(page.getByTestId('list-end')).toContainText('That’s everything in your Inbox');
  await expect(page.getByTestId('thread-list').getByText(/need(s)? you/i)).toHaveCount(0);
  // The car pool thread shows who wrote and how many messages.
  await expect(rowOf(page, 'Car pool')).toContainText('Koos, you');
  await expect(rowOf(page, 'Car pool').getByLabel('4 messages')).toBeVisible();
});

test('the sports day letter: one finding already in the calendar, Literata', async ({ page }) => {
  await openMail(page);
  await openThread(page, 'Sports day');
  const found = page.getByTestId('found');
  await expect(found).toContainText('Found in this mail');
  await expect(found).toContainText('Nothing left to add.');
  await expect(found).not.toContainText('Nothing is added until you say so.');
  await expect(found.getByTestId('finding')).toHaveCount(1);
  await expect(finding(page, 'Sports day · Fri 13 Nov, 09:00 to 14:30')).toContainText('In the calendar');
  // The plain text letter is shown in Literata.
  const family = await page.getByTestId('message-text').evaluate((el) => getComputedStyle(el).fontFamily);
  expect(family).toContain('Literata');
  await page.evaluate(() => document.fonts.ready);
  expect(await page.evaluate(() => document.fonts.check("16px 'Literata Variable'"))).toBe(true);
});

test('Add to Drift copies the text and says so; without a Drift address it is not offered', async ({ page, context, request }) => {
  await context.grantPermissions(['clipboard-read', 'clipboard-write']);
  await context.route('https://drift.example.org/**', (route) => route.fulfill({ status: 200, contentType: 'text/html', body: '<title>Drift</title>' }));
  await openMail(page);
  await openThread(page, 'Idris turns 8!');
  await expect(finding(page, /^Party/).getByRole('button', { name: 'Add to Drift' })).toHaveCount(0);

  const put = await request.put('/api/me/drift', { headers: await headers(request), data: { url: 'https://drift.example.org' } });
  expect(put.ok()).toBe(true);
  try {
    // Leaving Mail and coming back starts it again, which asks for the Drift address.
    await page.getByRole('link', { name: 'Calendar', exact: true }).first().click();
    await page.getByRole('link', { name: 'Mail', exact: true }).first().click();
    await openThread(page, 'Idris turns 8!');
    const popup = context.waitForEvent('page');
    await finding(page, /^Party/).getByRole('button', { name: 'Add to Drift' }).click();
    await expect(finding(page, /^Party/)).toContainText('Copied for Drift');
    expect(await page.evaluate(() => navigator.clipboard.readText())).toContain('Party');
    await (await popup).close();
  } finally {
    await request.put('/api/me/drift', { headers: await headers(request), data: { url: '' } });
  }
});

test('the birthday letter has one finding; Add to calendar puts the party on Saturday and Undo takes it back', async ({ page, request }) => {
  await openMail(page);
  await openThread(page, 'Idris turns 8!');
  await expect(page.getByTestId('found').getByTestId('finding')).toHaveCount(1);
  const party = finding(page, /^Party/);
  await expect(party).toContainText('Sat 21 Nov, 14:00 to 16:30');
  const before = await parties(request);
  await party.getByRole('button', { name: 'Add to calendar' }).click();
  await expect(party).toContainText('Added to the calendar');
  await expect.poll(() => parties(request)).toBe(before + 1);
  await party.getByRole('button', { name: 'Undo' }).click();
  await expect(party.getByRole('button', { name: 'Add to calendar' })).toBeVisible();
  await expect.poll(() => parties(request)).toBe(before);
});

test('from the mail to its event and back: the thread’s line opens the party in the calendar, its origin line opens the thread', async ({ page, request }) => {
  await openMail(page);
  await openThread(page, 'Idris turns 8!');
  const party = finding(page, /^Party/);
  const before = await parties(request);
  await party.getByRole('button', { name: 'Add to calendar' }).click();
  await expect(party).toContainText('Added to the calendar');
  const id = await party.getAttribute('data-finding');
  try {
    await expect(party.getByTestId('finding-open')).toBeVisible();
    const line = page.getByTestId('thread-event');
    await expect(line).toHaveText('In the calendar: Party, Sat 21 Nov 14:00');
    await line.click();
    // The calendar at that day, the party selected and its panel open; the selection's search is dropped once it is
    // open, leaving only the viewed day and view the calendar keeps in the address.
    await expect(page).toHaveURL(/\/calendar(\?(date|view)=[^&]*(&(date|view)=[^&]*)*)?$/);
    const origin = page.getByTestId('origin-line');
    await expect(origin).toContainText('From a mail from Yassine El Alaoui');
    await origin.getByRole('link').click();
    await expect(page.getByTestId('thread-subject')).toContainText('Idris turns 8!');
    await expect(page.getByTestId('thread-event')).toHaveText('In the calendar: Party, Sat 21 Nov 14:00');
  } finally {
    if (id) await request.post(`/api/mail/findings/${id}/undo`, { headers: await headers(request) });
  }
  await expect.poll(() => parties(request)).toBe(before);
});

test('E archives the open thread: the row leaves, the next thread opens and an Undo toast puts it back', async ({ page }) => {
  await openMail(page);
  await openThread(page, 'Can you take Tim to the dentist');
  const archived = page.url();
  await page.keyboard.press('e');
  await expect(rowOf(page, 'Can you take Tim to the dentist')).toHaveCount(0);
  // As in a mail client, the reader moves on to the next thread instead of going empty.
  // The row leaves in the press's frame; the next thread opens once the toast has painted, so wait for the address.
  await expect(page).not.toHaveURL(archived);
  await expect(page).toHaveURL(/\/mail\/inbox\/[^/]+$/);
  await expect(page.getByTestId('thread-pane')).toBeVisible();
  const toast = page.getByText('Archived', { exact: true });
  await expect(toast).toBeVisible();
  await page.getByRole('button', { name: 'Undo' }).click();
  await expect(rowOf(page, 'Can you take Tim to the dentist')).toBeVisible();
  // The Archive box of All accounts lists what is archived.
  await page.getByTestId('pane').getByRole('link', { name: /^Archive/ }).first().click();
  await expect(page.getByTestId('list-end')).toContainText('Archive');
});

test('the car pool thread folds to lines, shows its rollup and accepts an Update', async ({ page }) => {
  await openMail(page);
  await openThread(page, 'Car pool');
  await expect(page.getByTestId('thread-subject')).toContainText('Car pool for football, Wednesdays');
  const found = page.getByTestId('found');
  await expect(found).toContainText('Found in this thread');
  await expect(found).toContainText('Kept up to date as the thread goes on.');
  // Four messages: the first and the one before the newest are lines, one hides, the newest is open.
  await expect(page.getByTestId('message-line')).toHaveCount(2);
  await expect(page.getByTestId('message-open')).toHaveCount(1);
  await expect(page.getByRole('button', { name: 'Show 1 more message' })).toBeVisible();
  await page.getByRole('button', { name: 'Show 1 more message' }).click();
  await expect(page.getByTestId('message-line')).toHaveCount(3);
  // The rollup: the newest message asks for the 18th, and the 11th is already the reader's.
  const update = finding(page, 'Needs the car on Wed 18 Nov');
  await expect(update).toBeVisible();
  await expect(update.getByRole('button', { name: 'Update' })).toBeVisible();
  await update.getByRole('button', { name: 'Update' }).click();
  await expect(update).toContainText('Updated');
  await update.getByRole('button', { name: 'Undo' }).click();
  await expect(update.getByRole('button', { name: 'Update' })).toBeVisible();
  // The reply field is live (compose).
  await expect(page.getByRole('button', { name: /^Reply to Koos/ })).toBeEnabled();
  // The PDF of the third message opens in a new tab; mail-preview-print.spec.ts checks the inline ask.
  await page.getByRole('button', { name: /Open the message from Koos Bakker, 3 Nov/ }).click();
  const popup = page.context().waitForEvent('page');
  await page.getByRole('button', { name: /Car pool rota\.pdf/ }).click();
  await popup;
});

test('remote images stay blocked until the sender is allowed', async ({ page }) => {
  const puts: string[] = [];
  await page.route('**/api/mail/senders/**', async (route) => {
    puts.push(`${route.request().method()} ${decodeURIComponent(new URL(route.request().url()).pathname)} ${route.request().postData() ?? ''}`);
    await route.continue();
  });
  await openMail(page);
  // The seeded Rozenhoek newsletter is HTML with remote images (three pictures and a tracking pixel): the real body answer, no stub.
  await openUpdates(page);
  await openThread(page, 'Newsletter November');
  const bar = page.getByTestId('image-bar');
  await expect(bar).toContainText('Pictures off · 1 tracker blocked');
  const frame = page.getByTestId('message-frame');
  await expect(frame).toHaveAttribute('sandbox', 'allow-scripts allow-popups allow-popups-to-escape-sandbox');
  await expect(frame).toHaveAttribute('srcdoc', /De Rozenhoek nieuwsbrief/);
  await bar.getByRole('button', { name: /Show pictures from/ }).click();
  await expect(bar).toContainText('Pictures on');
  await expect(bar.getByRole('button', { name: /Hide pictures from/ })).toBeVisible();
  expect(puts[0]).toContain('PUT /api/mail/senders/');
  expect(puts[0]).toContain('"images":true');
  await bar.getByRole('button', { name: /Hide pictures from/ }).click();
  await expect(bar).toContainText('Pictures off');
});

test('a delivered reply updates the open thread through realtime', async ({ page, request }) => {
  await openMail(page);
  await openThread(page, 'waste calendar');
  const subject = 'Re: Does the new waste calendar reach you?';
  await expect(rowOf(page, 'waste calendar').getByLabel(/messages$/)).toHaveCount(0);
  const delivered = await request.post('/api/fake/mail/deliver', {
    headers: await headers(request),
    data: { to: 'home@harbour.test', from: 'post@gemeente.example', fromName: 'Gemeente', subject, body: 'Thank you, the calendar was sent again on Thursday.', inReplyTo: 'waste-calendar@gemeente.example' },
  });
  expect(delivered.status()).toBe(204);
  // No reload: the sync worker files it, realtime tells the page, and the open thread gains the message.
  await expect(rowOf(page, 'waste calendar').getByLabel('2 messages')).toBeVisible({ timeout: 30_000 });
  await expect(page.getByTestId('thread-pane')).toContainText('the calendar was sent again on Thursday');
});

test('search finds the letter and opens it beside the results', async ({ page }) => {
  await openMail(page);
  await page.getByRole('searchbox', { name: 'Search mail' }).fill('sports');
  await page.keyboard.press('Enter');
  await expect(page.getByRole('region', { name: 'Search results' })).toBeVisible();
  const hit = page.getByRole('region', { name: 'Search results' }).getByRole('button', { name: /Sports day on Friday 13 November/ }).first();
  await expect(hit).toBeVisible();
  await hit.click();
  await expect(page.getByTestId('thread-subject')).toContainText('Sports day');
});

test('Settings › Mail accounts finds the settings of an address, says why a sign-in failed, and adds the account', async ({ page }) => {
  await openMail(page);
  await page.getByRole('link', { name: 'Settings', exact: true }).first().click();
  await page.getByTestId('pane').getByRole('link', { name: 'Mail accounts' }).click();
  await expect(page.getByTestId('mail-accounts-settings')).toBeVisible();
  const accounts = page.getByTestId('mail-accounts-settings').getByRole('region', { name: 'Mail accounts' });
  await expect(accounts.getByTestId('mail-account')).toHaveCount(2);
  await expect(accounts).toContainText('jelle@harbour.test');
  await expect(accounts).toContainText('Home mailbox');

  await page.getByRole('button', { name: 'Add an account' }).click();
  const form = page.getByRole('form', { name: 'Add a mail account' });
  await form.getByLabel('Email address').fill('mila@harbour.test');
  await form.getByRole('button', { name: 'Find the settings' }).click();
  await expect(form.getByTestId('found-settings')).toContainText('imap.harbour.test (IMAP)');

  await form.getByLabel('Password').fill('not-the-password');
  await form.getByRole('button', { name: 'Add account' }).click();
  await expect(form.getByTestId('account-problem')).toContainText('refused the sign-in');
  await expect(accounts.getByTestId('mail-account')).toHaveCount(2);

  await form.getByLabel('Password').fill(TEST_USER.password);
  await form.getByRole('button', { name: 'Add account' }).click();
  await expect(accounts.getByTestId('mail-account')).toHaveCount(3);
  const added = accounts.getByTestId('mail-account').filter({ hasText: 'mila@harbour.test' });
  await expect(added).toBeVisible();

  // Put the seed back: remove it (nothing changes at the provider).
  await added.getByRole('button', { name: 'mila@harbour.test', exact: true }).click();
  await added.getByRole('button', { name: 'Remove mila@harbour.test' }).click();
  await added.getByRole('group', { name: 'Remove mila@harbour.test' }).getByRole('button', { name: 'Remove', exact: true }).click();
  await expect(accounts.getByTestId('mail-account')).toHaveCount(2);
});

for (const theme of ['light', 'dark'] as const satisfies readonly Theme[]) {
  test(`axe on the mail routes at 1440 px, ${theme}`, async ({ page }) => {
    test.setTimeout(120_000);
    await openMail(page, theme);
    const problems: string[] = [];
    const check = async (label: string) => {
      for (const problem of await serious(page)) problems.push(`${label}: ${problem}`);
    };
    await check('the Inbox');
    await openThread(page, 'Sports day');
    await expect(finding(page, /^Sports day/)).toBeVisible();
    await check('the letter');
    await openThread(page, 'Car pool');
    await expect(page.getByTestId('message-open')).toBeVisible();
    await check('the thread');
    await openUpdates(page);
    await check('Updates');
    await page.getByRole('link', { name: 'Back to the Inbox' }).click();
    await page.getByTestId('pane').getByRole('link', { name: 'Rules', exact: true }).click();
    await expect(page.getByRole('region', { name: 'Rules', exact: true })).toBeVisible();
    await check('Rules');
    expect(problems).toEqual([]);
  });
}

test.describe('the phone', () => {
  test.use({ viewport: { width: 375, height: 812 }, hasTouch: true, isMobile: true });

  for (const theme of ['light', 'dark'] as const satisfies readonly Theme[]) {
    test(`the Mail tab at 375 px, ${theme}: the title in the header row, the Updates row, the rows, a sheet with Add`, async ({ page, request }) => {
      await openMail(page, theme);
      await expect(page.getByTestId('phone-header')).toContainText('Mail');
      await expect(page.getByTestId('large-title')).toHaveCount(0);
      await expect(page.getByTestId('phone-box')).toContainText('Inbox');
      await expect(page.getByRole('group', { name: 'Show in the Inbox' })).toHaveCount(0);
      const updates = page.getByTestId('updates-row');
      await expect(updates).toBeVisible();
      expect((await updates.boundingBox())?.height ?? 0).toBeGreaterThanOrEqual(44);
      await expect(rowOf(page, 'Idris')).toBeVisible();
      await expect(page.getByTestId('list-end')).toBeVisible();
      expect(await serious(page)).toEqual([]);

      await rowOf(page, 'Idris').click();
      await expect(page.getByTestId('phone-thread')).toBeVisible();
      // On a phone the findings are one folded row under the sender line; a tap opens them.
      await page.getByTestId('phone-fold').getByRole('button').click();
      const party = finding(page, /^Party/);
      await expect(party).toBeVisible();
      // Findings come first, above the text.
      const found = await page.getByTestId('found').boundingBox();
      const text = await page.getByTestId('message-body').boundingBox();
      expect((found?.y ?? 0) < (text?.y ?? 0)).toBe(true);
      expect(await serious(page)).toEqual([]);
      const before = (await calendar(request)).summaries.length;
      await party.getByRole('button', { name: 'Add to calendar' }).click();
      await expect(party).toContainText('Added to the calendar');
      await party.getByRole('button', { name: 'Undo' }).click();
      await expect(party.getByRole('button', { name: 'Add to calendar' })).toBeVisible();
      await expect.poll(async () => (await calendar(request)).summaries.length).toBe(before);
      // The action row under the thread: Archive and Undo.
      await page.getByRole('toolbar', { name: 'This thread' }).getByRole('button', { name: 'Archive' }).click();
      await expect(page.getByTestId('phone-box')).toBeVisible();
      await page.getByRole('button', { name: 'Undo' }).click();
      await expect(rowOf(page, 'Idris')).toBeVisible();
    });
  }
});
