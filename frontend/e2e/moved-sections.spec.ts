/**
 * @file moved-sections.spec.ts
 * @description Care and Meals left the navigation, against the real seeded backend: the rail lists Mail, Calendar and Contacts with Settings at the foot, and the phone's tabs are Mail, Calendar and People; the care plan is Settings › Care plan in the Family group, on the pane and on the phone's Settings list; every old Care, Meals, Today and Family address leads on, to Settings › Care plan for the plan and to the calendar (at the day it named) for the rest.
 */
import { expect, test } from '@playwright/test';
import { openSignedIn } from './test-config';

const CALENDAR = /\/calendar(\?(date|view)=[^&]*(&(date|view)=[^&]*)*)?$/;

test.describe('desktop', () => {
  test.use({ viewport: { width: 1440, height: 900 } });

  test('the rail lists Mail, Calendar and Contacts, with Settings at the foot', async ({ page }) => {
    await openSignedIn(page, '/calendar');
    const links = page.getByRole('navigation', { name: 'Sections' }).getByRole('link');
    await expect(links).toHaveCount(3);
    for (const [i, [name, href]] of [['Mail', '/mail'], ['Calendar', '/calendar'], ['Contacts', '/contacts']].entries()) {
      await expect(links.nth(i)).toHaveAttribute('aria-label', name);
      await expect(links.nth(i)).toHaveAttribute('href', href);
    }
    await expect(page.getByTestId('rail').getByRole('link', { name: 'Settings', exact: true })).toBeVisible();
  });

  test('the care plan opens from the Settings pane, under Family', async ({ page }) => {
    await openSignedIn(page, '/settings/account');
    await page.getByTestId('pane').getByRole('link', { name: 'Care plan', exact: true }).click();
    await expect(page).toHaveURL(/\/settings\/care-plan$/);
    await expect(page.getByRole('heading', { level: 1, name: 'Care plan' })).toBeVisible();
    await expect(page.getByTestId('care-plan')).toBeVisible();
    await expect(page.getByTestId('care-status')).toBeVisible();
  });

  for (const [from, to] of [
    ['/care', /\/settings\/care-plan$/],
    ['/care/plan', /\/settings\/care-plan$/],
    ['/family/care', /\/settings\/care-plan$/],
    ['/family/care/plan', /\/settings\/care-plan$/],
    ['/care/today', CALENDAR],
    ['/care?day=2026-11-11', /\/calendar\?.*date=2026-11-11/],
    ['/meals', CALENDAR],
    ['/meals?week=2026-11-16', /\/calendar\?.*date=2026-11-16/],
    ['/today', CALENDAR],
    ['/family', CALENDAR],
    ['/family/today', CALENDAR],
    ['/family/meals', CALENDAR],
  ] as const) {
    test(`the old address ${from} leads on`, async ({ page }) => {
      await openSignedIn(page, from);
      await expect(page).toHaveURL(to);
    });
  }
});

test.describe('phone', () => {
  test.use({ viewport: { width: 375, height: 812 } });

  test('the tabs are Mail, Calendar, People and Settings, and Settings lists the care plan under Family', async ({ page }) => {
    await openSignedIn(page, '/calendar');
    await expect(page.getByTestId('phone-tabs').getByRole('link')).toHaveText(['Mail', 'Calendar', 'People', 'Settings']);
    await openSignedIn(page, '/settings');
    await page.getByRole('region', { name: 'Family' }).getByRole('link', { name: /Care plan/ }).click();
    await expect(page).toHaveURL(/\/settings\/care-plan$/);
    await expect(page.getByTestId('care-plan')).toBeVisible();
  });
});
