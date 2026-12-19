/**
 * @file phone-calendar-grid-labels.spec.ts
 * @description The phone's Calendar tab: the "Added" toast is as wide as the screen between its margins (not a word per line), the top bar has no Details icon once an event sheet is closed, and an event added for another day moves the view to that day and lights its new row.
 */
import { expect, test } from '@playwright/test';
import { openSignedIn, pinClock } from './test-config';
import { unique } from './calendar-helpers';

test.use({ viewport: { width: 390, height: 844 }, hasTouch: true });

test('Added toast is wide, the new event\'s day opens with its row lit, and no Details icon stays', async ({ page }) => {
  await pinClock(page);
  await openSignedIn(page, '/calendar');
  const name = unique('Phone event');
  const phone = page.getByTestId('calendar-phone');
  await page.getByTestId('phone-tabs').getByRole('button', { name: 'New event' }).click();
  const dialog = page.getByRole('dialog', { name: 'New event' });
  await dialog.getByLabel('Title').fill(`${name} Wed 15:30 `);
  await dialog.getByRole('button', { name: /^Add/ }).click();
  const toast = page.getByTestId('toast');
  await expect(toast).toContainText('Added');
  const box = await toast.boundingBox();
  expect(box?.width ?? 0).toBeGreaterThan(300);
  expect(box?.height ?? 999).toBeLessThan(90);
  // The view is on the event's day, and its row is lit for a moment.
  await expect(phone.getByRole('heading', { level: 3 })).toContainText('Wednesday');
  const row = phone.locator('li[data-fresh]').filter({ hasText: name });
  await expect(row).toHaveCount(1);
  // An event sheet closed leaves no Details icon.
  await phone.getByRole('button', { name: new RegExp(name) }).first().click();
  await expect(page.getByRole('button', { name: 'Details' })).toBeVisible();
  await page.getByRole('button', { name: /^Close/ }).first().click();
  await expect(page.getByRole('button', { name: 'Details' })).toHaveCount(0);
});
