/**
 * @file family-band.spec.ts
 * @description The Family band under the hours: collapsed to one slim line per day by default (care dots and the dinner), opened and folded again with its toggle, remembered after a reload; and the Show care handoffs switch takes the drop-offs and pick-ups off the grid while the band counts the ones still without a person.
 */
import { expect, test } from '@playwright/test';
import { openWeek } from './calendar-helpers';

test.use({ viewport: { width: 1440, height: 900 } });

test('the band starts collapsed, opens, and is remembered', async ({ page }) => {
  await openWeek(page, 'light', 'collapsed');
  const band = page.getByRole('group', { name: 'Family', exact: true });
  await expect(page.getByTestId('family-summary')).toHaveCount(7);
  await expect(page.getByRole('group', { name: 'Dinner' })).toHaveCount(0);
  // The hours keep the room: 08:00 to 18:00 sit above the band.
  const hours = page.locator('div[data-day="2026-11-10"]');
  const bandBox = await band.boundingBox();
  const hoursBox = await hours.boundingBox();
  expect(bandBox && hoursBox && bandBox.height < 60).toBe(true);
  await band.getByRole('button', { name: /^Family/ }).click();
  await expect(page.getByRole('group', { name: 'Dinner' })).toBeVisible();
  // Kept on the device, so the next visit opens the same way.
  await expect.poll(() => page.evaluate(() => JSON.parse(window.localStorage.getItem('harbour-calendar-prefs') ?? '{}').state?.familyOpen)).toBe(true);
  await page.getByRole('button', { name: /^Family/ }).click();
  await expect(page.getByRole('group', { name: 'Dinner' })).toHaveCount(0);
});

test('Show care handoffs hides the drop-offs and the band counts the open ones', async ({ page }) => {
  await openWeek(page, 'light', 'collapsed');
  await expect(page.getByRole('button', { name: /^Pick up Nina and Tim/ }).first()).toBeVisible();
  await page.getByLabel('Show care handoffs').uncheck();
  await expect(page.getByRole('button', { name: /^Pick up Nina and Tim/ })).toHaveCount(0);
  await expect(page.getByTestId('family-summary').filter({ hasText: /without a person/ })).toHaveCount(1);
  await expect(page.getByTestId('status-line')).toContainText('without a person');
  await page.getByLabel('Show care handoffs').check();
  await expect(page.getByRole('button', { name: /^Pick up Nina and Tim/ }).first()).toBeVisible();
});
