/**
 * @file calendar-view-toggle.spec.ts
 * @description The calendar's view menu and its week numbers on the seed's week (Monday 9 November 2026, ISO week 46), against the real backend with its seeded household, signed in as Jelle: the view menu lists the views and a change shows, the Week header, a Month row and the mini month say "Week 46", and a person's row in the pane has the calendar menu with its colour row.
 */
import { expect, test } from '@playwright/test';
import { chooseView, openWeek } from './calendar-helpers';

test.use({ viewport: { width: 1440, height: 920 } });

test.beforeEach(async ({ page }) => {
  await openWeek(page);
});

test('week numbers show in the week header, the month rows and under the mini month', async ({ page }) => {
  await expect(page.getByLabel('Week 46', { exact: true }).first()).toBeVisible();
  await expect(page.getByTestId('calendar-pane').getByText('Week 46', { exact: true })).toBeVisible();
  await chooseView(page, 'Month');
  await expect(page.getByRole('rowheader', { name: 'Week 46' })).toBeVisible();
});

test('a person row has a menu with Show only this, Hide, Colour and Settings', async ({ page }) => {
  const pane = page.getByTestId('calendar-pane');
  await pane.getByText('Jelle', { exact: true }).click({ button: 'right' });
  const menu = page.getByRole('menu');
  for (const name of ['Show only this', 'Hide', 'Settings']) await expect(menu.getByRole('menuitem', { name })).toBeVisible();
  await expect(menu.getByRole('group', { name: 'Colour' })).toBeVisible();
  await menu.getByRole('menuitem', { name: 'Hide' }).click();
  await expect(pane.getByRole('checkbox', { name: 'Jelle' })).not.toBeChecked();
});

test('the view menu lists six named views with the current one checked and changes the view', async ({ page }) => {
  const button = page.getByRole('button', { name: 'View: Week' });
  await button.click();
  const menu = page.getByRole('menu', { name: 'View' });
  for (const name of ['Day', 'Week', 'Month', 'Lanes', 'Year', 'Agenda']) await expect(menu.getByRole('menuitemradio', { name })).toBeVisible();
  await expect(menu.getByRole('menuitemradio', { name: 'Week' })).toHaveAttribute('aria-checked', 'true');
  await menu.getByRole('menuitemradio', { name: 'Month' }).click();
  await expect(page.getByRole('grid', { name: 'Month' })).toBeVisible();
  await expect(page.getByRole('button', { name: 'View: Month' })).toBeVisible();
});
