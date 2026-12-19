/**
 * @file calendar-agenda.spec.ts
 * @description The Agenda on the seed's week (Monday 9 November 2026), against the real backend with its seeded household, signed in as Jelle. The Agenda lists 28 days with the dinner and care lines and folds the empty days; a page more adds 28 days; `?view=agenda` opens the Agenda. The H3-style snapshot of the Agenda is listed for the orchestrator, not updated here.
 */
import { expect, test } from '@playwright/test';
import { chooseView, openWeek } from './calendar-helpers';

test.use({ viewport: { width: 1440, height: 920 } });

test.beforeEach(async ({ page }) => {
  await openWeek(page);
});

test('the Agenda lists the days that have something on and folds the rest', { tag: '@visual' }, async ({ page }) => {
  await chooseView(page, 'Agenda');
  const agenda = page.getByTestId('agenda');
  await expect(agenda).toBeVisible();
  // The seed week: Monday has Deep work, the days have dinners.
  const monday = agenda.locator('[data-date="2026-11-09"]');
  await expect(monday.getByRole('button', { name: /Deep work/ })).toBeVisible();
  await expect(monday.getByText('Dinner', { exact: true })).toBeVisible();
  await expect(agenda.getByTestId('agenda-day').first()).toHaveAttribute('data-date', '2026-11-09');
  await expect(page.getByRole('button', { name: 'Show 28 more days' })).toBeVisible();
  await expect(page).toHaveScreenshot('agenda.png', { mask: [page.getByTestId('status-line')], maxDiffPixelRatio: 0.02 });
});

test('a page more adds 28 days, then the list can jump ahead', async ({ page }) => {
  await chooseView(page, 'Agenda');
  await expect(page.getByTestId('agenda')).toBeVisible();
  await page.getByRole('button', { name: 'Show 28 more days' }).click();
  await expect(page.getByRole('button', { name: 'Jump ahead 56 days' })).toBeVisible();
  await expect(page.getByTestId('agenda').locator('[data-date="2026-11-09"]')).toBeVisible();
});

test('?view=agenda opens the Agenda', async ({ page }) => {
  await page.goto('/calendar?view=agenda');
  await expect(page.getByTestId('agenda')).toBeVisible();
  await expect(page).toHaveURL(/view=agenda/);
});
