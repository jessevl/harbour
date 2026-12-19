/**
 * @file year-view.spec.ts
 * @description The Year view on the seed's year: twelve mini-months, the busy days of the seeded week shaded with dots, today ringed, a press on a day opens it in Day view, and the arrow keys move between days.
 */
import { expect, test } from '@playwright/test';
import { openWeek } from './calendar-helpers';

test.use({ viewport: { width: 1440, height: 920 } });

async function openYear(page: import('@playwright/test').Page) {
  await openWeek(page);
  await page.getByRole('button', { name: /Week/ }).first().click();
  await page.getByRole('menuitemradio', { name: 'Year' }).click();
  await expect(page.getByTestId('year-view')).toBeVisible();
}

test('the year shows twelve months with busy days shaded and today ringed', async ({ page }) => {
  await openYear(page);
  await expect(page.getByTestId('year-view').getByRole('grid')).toHaveCount(12);
  const busy = page.locator('[data-date="2026-11-10"]');
  await expect.poll(async () => Number(await busy.getAttribute('data-level'))).toBeGreaterThan(0);
  await expect(busy).toHaveAccessibleName(/events/);
  await expect(page.locator('[data-date="2026-11-09"]')).toHaveAttribute('aria-current', 'date');
  await expect(page.locator('[data-date="2026-06-20"]')).toHaveAttribute('data-level', '0');
});

test('a press on a day opens it in Day view', async ({ page }) => {
  await openYear(page);
  await page.locator('[data-date="2026-11-10"]').click();
  await expect(page.getByRole('button', { name: /Tuesday 10 November/ })).toBeVisible();
  await expect(page.getByTestId('year-view')).toHaveCount(0);
});

test('the arrow keys move between days', async ({ page }) => {
  await openYear(page);
  await page.locator('[data-date="2026-11-09"]').focus();
  await page.keyboard.press('ArrowRight');
  await expect(page.locator('[data-date="2026-11-10"]')).toBeFocused();
  await page.keyboard.press('ArrowDown');
  await expect(page.locator('[data-date="2026-11-17"]')).toBeFocused();
  await page.keyboard.press('Enter');
  await expect(page.getByTestId('year-view')).toHaveCount(0);
});

test('all twelve months fit on a 1440x900 screen', async ({ page }) => {
  await page.setViewportSize({ width: 1440, height: 900 });
  await openYear(page);
  await expect(page.locator('[data-date="2026-12-31"]')).toBeInViewport({ ratio: 1 });
  await expect(page.locator('[data-date="2026-01-01"]')).toBeInViewport({ ratio: 1 });
});
