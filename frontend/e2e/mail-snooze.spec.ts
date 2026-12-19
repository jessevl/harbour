/**
 * @file mail-snooze.spec.ts
 * @description Snooze on the seeded household: a thread under Updates snoozed from the bar until Tomorrow 07:30 leaves Updates, shows in the Snoozed box with "Until <day> 07:30", and "Wake now" brings it back to the Inbox; the row menu offers the same ready times. The page keeps the real clock here (not the seed's Monday): mail's clock and its wake job run on the server's real time, which HARBOUR_NOW does not move, so a time the pinned page called tomorrow would already be past. The wake job itself is tested in Go. Every change is put back, since the seed is shared with the other specs.
 */
import { expect, test } from '@playwright/test';
import { openMail, openThread, openUpdates, rowOf } from './mail-open';

test.describe.configure({ mode: 'serial' });
test.use({ viewport: { width: 1440, height: 920 } });

test('a snoozed thread leaves the Inbox, waits in Snoozed with its time and wakes by hand', async ({ page }) => {
  await openMail(page, 'light', { pin: false });
  const subject = 'Your parcel has shipped';
  await openUpdates(page);
  await openThread(page, subject);
  await page.getByRole('toolbar', { name: 'Tools' }).getByRole('button', { name: 'Snooze', exact: true }).click();
  await expect(page.getByRole('menuitem', { name: 'Tomorrow 07:30' })).toBeVisible();
  await expect(page.getByRole('menuitem', { name: 'Pick a time…' })).toBeVisible();
  await page.getByRole('menuitem', { name: 'Tomorrow 07:30' }).click();
  await expect(page.getByText(/Snoozed until tomorrow 07:30/)).toBeVisible();
  await expect(rowOf(page, subject)).toHaveCount(0);

  const pane = page.getByTestId('pane');
  await pane.getByRole('link', { name: /^Snoozed/ }).click();
  const row = rowOf(page, subject);
  await expect(row).toBeVisible();
  await expect(row.locator('[data-time]')).toHaveText(/^Until \w{3} 07:30$/);

  await openThread(page, subject);
  await page.getByRole('button', { name: 'Snooze', exact: true }).click();
  await page.getByRole('menuitem', { name: 'Wake now' }).click();
  await expect(rowOf(page, subject)).toHaveCount(0);
  await pane.getByRole('link', { name: /^Inbox/ }).first().click();
  await openUpdates(page);
  await expect(rowOf(page, subject)).toBeVisible();
});

test('the row menu offers the ready times and snoozing from it takes the thread away', async ({ page }) => {
  await openMail(page, 'light', { pin: false });
  const subject = 'Your parcel has shipped';
  await openUpdates(page);
  await rowOf(page, subject).click({ button: 'right' });
  await page.getByRole('menuitem', { name: 'Snooze' }).click();
  await expect(page.getByRole('menuitem', { name: 'Tomorrow 07:30' })).toBeVisible();
  await expect(page.getByRole('menuitem', { name: 'Pick a time…' })).toBeVisible();
  await page.getByRole('menuitem', { name: 'Tomorrow 07:30' }).click();
  await expect(rowOf(page, subject)).toHaveCount(0);

  // Put the seed back.
  await page.getByTestId('pane').getByRole('link', { name: /^Snoozed/ }).click();
  await openThread(page, subject);
  await page.getByRole('button', { name: 'Snooze', exact: true }).click();
  await page.getByRole('menuitem', { name: 'Wake now' }).click();
  await page.getByTestId('pane').getByRole('link', { name: /^Inbox/ }).first().click();
  await openUpdates(page);
  await expect(rowOf(page, subject)).toBeVisible();
});
