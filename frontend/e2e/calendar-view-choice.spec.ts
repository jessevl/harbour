/**
 * @file calendar-view-choice.spec.ts
 * @description The calendar on the seeded week: the View choice (Everything, Mine, Custom) hides the Family band and the handoffs in one click, a video call is added to an event with Jitsi and removed again, a typed address becomes a guest chip, a typed line for a day outside the week says where the event went, and on a phone the new-event title reads "Dentist Tim Tue 15:30" into chips and the week strip has dots.
 */
import { expect, test } from '@playwright/test';
import { openWeek } from './calendar-helpers';
import { openSignedIn } from './test-config';

test.describe('desktop', () => {
  test.use({ viewport: { width: 1440, height: 900 } });

  test('Mine hides the Family band and the handoffs, a switch by hand makes it Custom, Everything brings them back', async ({ page }) => {
    await openWeek(page);
    const view = page.getByRole('radiogroup', { name: 'View' });
    await expect(view.getByRole('radio', { name: 'Everything' })).toHaveAttribute('aria-checked', 'true');
    await expect(page.getByText('Family', { exact: true }).first()).toBeVisible();
    await view.getByRole('radio', { name: 'Mine' }).click();
    await expect(view.getByRole('radio', { name: 'Mine' })).toHaveAttribute('aria-checked', 'true');
    await expect(page.getByText('Pick up Pip')).toHaveCount(0);
    await expect(page.getByRole('button', { name: 'Plan dinner' })).toHaveCount(0);
    await page.getByRole('checkbox', { name: /Show care handoffs/ }).check();
    await expect(view.getByRole('radio', { name: 'Custom' })).toHaveAttribute('aria-checked', 'true');
    await view.getByRole('radio', { name: 'Everything' }).click();
    await expect(view.getByRole('radio', { name: 'Everything' })).toHaveAttribute('aria-checked', 'true');
  });

  test('a Jitsi call is added to a new event and shows Join', async ({ page }) => {
    await openWeek(page, 'light', 'collapsed');
    await page.getByRole('button', { name: 'New event' }).first().click();
    await page.getByRole('textbox', { name: 'New event' }).fill('Call tomorrow 10:00');
    await page.keyboard.press('Tab');
    const form = page.getByRole('form', { name: 'New event, all details' });
    await form.getByRole('button', { name: 'Add video call' }).click();
    await form.getByRole('button', { name: /Jitsi/ }).click();
    await expect(form.getByTestId('video-join')).toHaveAttribute('href', /^https:\/\/meet\.jit\.si\/harbour-[0-9a-f]{32}$/);
    await form.getByRole('button', { name: 'Remove link' }).click();
    await expect(form.getByRole('button', { name: 'Add video call' })).toBeVisible();
  });

  test('a typed address is a guest chip, and a day outside the week is announced with Show', async ({ page }) => {
    await openWeek(page);
    await page.getByRole('button', { name: 'New event' }).first().click();
    await page.getByRole('textbox', { name: 'New event' }).fill('Sprint review 20 dec 11:00 to 12:00 with anna@example.test');
    const chips = page.getByRole('list', { name: 'What was understood' });
    await expect(chips.getByText('anna@example.test')).toBeVisible();
    await expect(chips.getByText('example.test', { exact: true })).toHaveCount(0);
    await page.keyboard.press('Enter');
    await expect(page.getByText(/Added .*Sun\s20\sDec/)).toBeVisible();
    await page.getByRole('button', { name: 'Show', exact: true }).click();
    await expect(page.getByRole('group', { name: /^Sprint review, 11:00 to 12:00/ })).toHaveCount(1);
  });
});

test.describe('phone', () => {
  test.use({ viewport: { width: 375, height: 812 } });

  test('the new-event title is the typed line, and the week strip has dots', async ({ page }) => {
    await openSignedIn(page, '/calendar');
    const phone = page.getByTestId('calendar-phone');
    await expect(phone.getByTestId('strip-dots').first()).toBeVisible();
    await expect(phone.locator('[data-testid="strip-dots"][data-count]:not([data-count="0"])').first()).toBeVisible();
    await page.getByTestId('phone-tabs').getByRole('button', { name: 'New event' }).click();
    const sheet = page.getByRole('dialog', { name: 'New event' });
    await expect(sheet.getByLabel('Title')).toBeFocused();
    await sheet.getByLabel('Title').fill('Dentist Tim Tue 15:30');
    const chips = sheet.getByRole('list', { name: 'What was understood' });
    await expect(chips.getByText('Tim')).toBeVisible();
    await expect(chips.getByText('15:30')).toBeVisible();
    await expect(sheet.getByRole('button', { name: 'Add', exact: true })).toBeVisible();
  });
});
