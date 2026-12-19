/**
 * @file suite-switcher.spec.ts
 * @description The app switcher in the rail foot: with HARBOUR_SUITE_APPS set on the test backend (Drift=https://drift.test) the rail shows the switcher and its menu lists Drift as a link beside this app; when the server lists no other app there is no switcher. Also the sync dot after the docked pane's section name.
 */
import { expect, test } from '@playwright/test';
import { openSignedIn } from './test-config';

test.use({ viewport: { width: 1440, height: 900 } });

test('the rail shows the switcher and its menu lists the other app', async ({ page }) => {
  await openSignedIn(page, '/calendar');
  const rail = page.getByTestId('rail');
  await rail.getByTestId('app-switcher').click();
  const menu = page.getByRole('menu');
  await expect(menu.getByRole('menuitem', { name: /Drift/ })).toHaveAttribute('href', 'https://drift.test');
  // The sync dot is after a title, not in the rail: the pane's section name while the pane docks, else the bar's.
  await expect(page.locator('[data-frame-pane-head]').getByTestId('sync-dot')).toBeVisible();
  await expect(page.locator('[data-docked-bar]').getByTestId('sync-dot')).toHaveCount(0);
  await expect(rail.getByTestId('sync-dot')).toHaveCount(0);
});

test('without the variable there is no switcher', async ({ page }) => {
  await page.route('**/api/suite/apps', (route) => route.fulfill({ json: { apps: [] } }));
  await openSignedIn(page, '/calendar');
  await expect(page.getByTestId('rail')).toBeVisible();
  await expect(page.getByTestId('app-switcher')).toHaveCount(0);
});
