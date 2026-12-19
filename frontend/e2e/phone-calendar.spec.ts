/**
 * @file phone-calendar.spec.ts
 * @description The phone's Calendar tab at 375 px against the seeded backend: the week strip's days and the controls are at least 44 px, an event row opens its menu as a sheet (a right click stands in for the long press, which opens the same menu), and the menu's Open opens the event in the details sheet. Nothing is changed.
 */
import { expect, test } from '@playwright/test';
import { unique } from './calendar-helpers';
import { openSignedIn, pinClock } from './test-config';

test.use({ viewport: { width: 375, height: 812 } });

test('the week strip and the controls are 44 px targets', async ({ page }) => {
  await openSignedIn(page, '/calendar');
  const phone = page.getByTestId('calendar-phone');
  await expect(phone).toBeVisible();
  const targets = [...(await phone.getByRole('group', { name: 'Days of the week' }).getByRole('button').all()), phone.getByRole('button', { name: 'Previous week' }), phone.getByRole('button', { name: 'Today' }), page.getByTestId('phone-tabs').getByRole('button', { name: 'New event' })];
  for (const target of targets) {
    const box = await target.boundingBox();
    expect(box?.height ?? 0).toBeGreaterThanOrEqual(43.5);
    expect(box?.width ?? 0).toBeGreaterThanOrEqual(43.5);
  }
});

test('an event row opens its menu as a sheet, and Open shows the event', async ({ page }) => {
  await pinClock(page);
  await openSignedIn(page, '/calendar');
  const rows = page.getByTestId('calendar-phone').getByRole('list', { name: 'Events' }).getByRole('button');
  await expect(rows.first()).toBeVisible();
  await rows.first().click({ button: 'right' });
  const menu = page.getByRole('menu');
  await expect(menu).toBeVisible();
  await menu.getByRole('menuitem', { name: 'Open', exact: true }).click();
  await expect(page.getByRole('heading', { name: 'Event', exact: true })).toBeVisible();
});

test('New event is a sheet with 16 px inputs; saving puts the event in the day list', async ({ page }) => {
  const title = unique('Phone event');
  await openSignedIn(page, '/calendar');
  const phone = page.getByTestId('calendar-phone');
  await page.getByTestId('phone-tabs').getByRole('button', { name: 'New event' }).click();
  const sheet = page.getByRole('dialog', { name: 'New event' });
  await expect(sheet).toBeVisible();
  const input = sheet.getByLabel('Title');
  await input.fill(title);
  expect(await input.evaluate((el) => parseFloat(getComputedStyle(el).fontSize))).toBeGreaterThanOrEqual(16);
  await expect(sheet.getByRole('button', { name: /^Day/ })).toBeVisible();
  await sheet.getByRole('button', { name: 'Add', exact: true }).click();
  await expect(sheet).toBeHidden();
  const row = phone.getByRole('list', { name: 'Events' }).getByRole('button', { name: new RegExp(title) });
  await expect(row).toBeVisible();
  // The create has reached the server (the temporary id is replaced) before the row's menu opens, so Delete addresses the saved event.
  await expect(page.getByRole('img', { name: 'Everything is saved' })).toBeVisible();
  // Put it back: the row's menu and Delete, which has Undo instead of a question.
  await row.click({ button: 'right' });
  await page.getByRole('menuitem', { name: 'Delete', exact: true }).click();
  await expect(row).toBeHidden();
});
