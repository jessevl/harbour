/**
 * @file mail-reminders-sender-card.spec.ts
 * @description Mail features in the real browser on the seeded household: "Remind me if no reply" chosen in the Send menu shows as a chip, the sent thread appears under Waiting for reply and Cancel takes it away; the sender's contact card opens on hover with icon-led actions, closes on Escape and Search their mail fills the search; Compact rows are chosen in Settings › Mail list (the list has no button for it), stay after a reload and keep the hover buttons off the first line; the designed newsletter is inverted in the dark theme and Show original colours toggles it. Everything sent is put back as far as the seed allows.
 */
import { expect, test } from '@playwright/test';
import { auth, draftIds, putBack, reopenDraft, startReply, typeBody } from './compose-helpers';
import { openMail, openThread, setRowDensity } from './mail-open';

test.describe.configure({ mode: 'serial' });
test.use({ viewport: { width: 1440, height: 920 } });

let keep = new Set<string>();
test.beforeEach(async ({ request }) => {
  keep = await draftIds(request);
});
test.afterEach(async ({ request }) => {
  await putBack(request, keep);
});

test('a reminder set from the Send menu waits under Waiting for reply and can be cancelled', async ({ page, request }) => {
  test.setTimeout(90_000);
  // The reminder's time is checked against the real clock, so the page's clock is not pinned to the seed's Monday.
  await openMail(page, 'light', { pin: false });
  await startReply(page);
  await typeBody(page, ['Hi Wil, REMIND-R3 see you then.']);
  await page.getByRole('button', { name: 'Send later' }).click();
  await page.getByRole('menuitem', { name: '3 days' }).click();
  await expect(page.getByTestId('send-reminder')).toContainText('Remind me in 3 days if no reply');
  await page.getByRole('button', { name: 'Send', exact: true }).click();
  await expect(page.getByTestId('toast').first()).toContainText('Sent to');
  // The reminder is made when the mail has gone, after the Undo window.
  await expect
    .poll(async () => ((await (await request.get('/api/mail/reminders', { headers: await auth(request) })).json()) as unknown[]).length, { timeout: 40_000 })
    .toBe(1);
  await page.getByTestId('pane').getByRole('link', { name: /^Waiting for reply/ }).click();
  const row = page.getByTestId('waiting-row');
  await expect(row).toHaveCount(1, { timeout: 30_000 });
  await expect(row).toContainText('Play date Saturday?');
  await row.getByRole('button', { name: /^Cancel the reminder/ }).click();
  await expect(page.getByTestId('waiting-empty')).toBeVisible();
  const left = (await (await request.get('/api/mail/reminders', { headers: await auth(request) })).json()) as unknown[];
  expect(left).toHaveLength(0);
});

test('a reminder chosen while writing is still on the draft after closing it and opening it from Drafts', async ({ page }) => {
  test.setTimeout(90_000);
  await openMail(page, 'light', { pin: false });
  await page.getByRole('button', { name: 'Write a mail' }).click();
  const win = page.getByTestId('floating-window');
  await win.getByTestId('compose-body').click();
  await page.keyboard.type('REMIND-KEEP half a thought');
  await win.getByRole('button', { name: 'Send later' }).click();
  await page.getByRole('menuitem', { name: '3 days' }).click();
  await expect(page.getByTestId('send-reminder')).toContainText('Remind me in 3 days if no reply');
  await win.getByRole('button', { name: 'Close' }).click();
  await expect(win).toHaveCount(0);
  await reopenDraft(page);
  await expect(page.getByTestId('compose-body')).toContainText('REMIND-KEEP');
  await expect(page.getByTestId('send-reminder')).toContainText('Remind me in 3 days if no reply');
});

test('the sender card opens on hover, shows icon-led actions, closes on Escape and searches their mail', async ({ page }) => {
  await openMail(page);
  await openThread(page, 'Idris turns 8');
  const trigger = page.getByTestId('sender-trigger').filter({ hasText: 'Yassine El Alaoui' }).first();
  await trigger.hover();
  const card = page.getByTestId('sender-card');
  await expect(card).toBeVisible({ timeout: 5000 });
  await expect(card).toContainText('Yassine El Alaoui');
  await expect(card).toContainText('@');
  for (const name of ['Write a mail', 'Search their mail']) {
    const action = card.getByRole('button', { name });
    await expect(action).toBeVisible();
    await expect(action.locator('svg')).toHaveCount(1);
  }
  await trigger.focus();
  await page.keyboard.press('Escape');
  await expect(card).toBeHidden();
  await page.mouse.move(5, 5);
  await trigger.hover();
  await expect(card).toBeVisible({ timeout: 5000 });
  await card.getByRole('button', { name: 'Search their mail' }).click();
  await expect(page).toHaveURL(/\/mail\/search/);
  await expect(page).toHaveURL(/from=/);
});

test('Compact rows, chosen in Settings › Mail list, stay after a reload, and the hover buttons take the place of the time', async ({ page }) => {
  await openMail(page);
  await expect(page.getByTestId('density-toggle')).toHaveCount(0);
  const comfortable = (await page.getByTestId('thread-row').first().boundingBox())?.height ?? 0;
  await setRowDensity(page, 'Compact');
  const compact = (await page.getByTestId('thread-row').first().boundingBox())?.height ?? 0;
  expect(compact).toBeGreaterThan(0);
  expect(compact).toBeLessThan(comfortable);
  const first = page.getByTestId('thread-row').first();
  await first.hover();
  // A Compact row is one line: the quick actions take the place of the time while they show.
  await expect(first.getByTestId('row-flags')).toBeVisible();
  await expect(first.locator('[data-time]')).toHaveCount(0);
  await page.reload();
  await expect(page.getByTestId('thread-row').first()).toBeVisible();
  expect((await page.getByTestId('thread-row').first().boundingBox())?.height ?? 0).toBeCloseTo(compact, 0);
  await setRowDensity(page, 'Comfortable');
  expect((await page.getByTestId('thread-row').first().boundingBox())?.height ?? 0).toBeCloseTo(comfortable, 0);
});

test('in the dark theme a designed newsletter is inverted and Show original colours toggles it', async ({ page, request }) => {
  // A mail with its own colours (the seeded newsletter has none), delivered for this test.
  const delivered = await request.post('/api/fake/mail/deliver', {
    headers: await auth(request),
    data: { to: 'jelle@harbour.test', from: 'shop@designed.example', fromName: 'Designed Shop', subject: 'DESIGNED-R3 sale', body: 'Sale', html: '<table bgcolor="#ffffff" width="100%"><tr><td style="background-color:#fff7e6;color:#222">Big sale today</td></tr></table>' },
  });
  expect(delivered.ok()).toBe(true);
  await openMail(page, 'dark');
  await openThread(page, 'DESIGNED-R3 sale');
  const frame = page.getByTestId('message-frame');
  await expect(frame).toHaveAttribute('srcdoc', /invert\(/);
  const button = page.getByRole('button', { name: 'Show original colours' });
  await button.click();
  await expect(frame).not.toHaveAttribute('srcdoc', /invert\(/);
  await page.getByRole('button', { name: 'Adapt colours to the dark theme' }).click();
  await expect(frame).toHaveAttribute('srcdoc', /invert\(/);
});
