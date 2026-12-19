/**
 * @file calendar-guests-work-view.spec.ts
 * @description The calendar on the seeded week: guests are added while an event is created (and the event keeps them), the Work view hides the family's items and the key v cycles the views, a weekday typed while another week is on screen means that week's day and the toast has Undo, and care handoffs are bars across the column that leave the meetings their width.
 */
import { expect, test } from '@playwright/test';
import { backToSeed, openWeek, unique } from './calendar-helpers';
import { adminToken, openSignedIn } from './test-config';

// The events these tests make are taken away after each, so none covers or crowds a later spec's slot.
test.afterEach(async ({ request }) => backToSeed(request));

test.describe('desktop', () => {
  test.use({ viewport: { width: 1440, height: 900 } });

  test('guests added in the new-event panel are on the event when it is created', async ({ page, request }) => {
    const name = unique('Review');
    await openWeek(page, 'light', 'collapsed');
    await page.getByRole('button', { name: 'New event' }).first().click();
    await page.getByRole('textbox', { name: 'New event' }).fill(`${name} tomorrow 10:00`);
    await page.keyboard.press('Tab');
    const form = page.getByRole('form', { name: 'New event, all details' });
    const field = form.getByTestId('new-guests').getByRole('combobox');
    await field.fill('priya@example.org');
    await field.press('Enter');
    await expect(form.getByTestId('new-guests')).toContainText('priya@example.org');
    await form.getByRole('button', { name: 'Create event' }).click();
    const headers = { Authorization: await adminToken(request) };
    await expect
      .poll(async () => {
        const found: { instances: Array<{ summary: string; object: string }> } = await (await request.get('/api/calendar/range?from=2026-11-09&to=2026-11-23&tz=Europe/Amsterdam', { headers })).json();
        const id = found.instances.find((i) => i.summary === name)?.object;
        if (!id) return 0;
        const object = (await (await request.get(`/api/calendar/objects/${id}`, { headers })).json()) as { master: { attendees?: Array<{ email: string }> } };
        return object.master.attendees?.filter((a) => a.email === 'priya@example.org').length ?? 0;
      })
      .toBe(1);
  });

  test('Work shows only my own and work calendars, v cycles the views and the choice is in the bar', async ({ page }) => {
    await openWeek(page);
    const view = page.getByRole('radiogroup', { name: 'View' });
    await expect(view.getByRole('radio')).toHaveText(['Everything', 'Mine', 'Work']);
    await view.getByRole('radio', { name: 'Work' }).click();
    await expect(view.getByRole('radio', { name: 'Work' })).toHaveAttribute('aria-checked', 'true');
    await expect(page.getByRole('button', { name: 'Plan dinner' })).toHaveCount(0);
    await expect(page.getByText('Oma and Opa away')).toHaveCount(0);
    await expect(page.getByText("Lunch at Oma and Opa's")).toHaveCount(0);
    await expect(page.getByRole('checkbox', { name: /Work calendars/ })).toBeChecked();
    await page.keyboard.press('v');
    await expect(view.getByRole('radio', { name: 'Everything' })).toHaveAttribute('aria-checked', 'true');
    await page.keyboard.press('v');
    await expect(view.getByRole('radio', { name: 'Mine' })).toHaveAttribute('aria-checked', 'true');
    await page.keyboard.press('v');
    await expect(view.getByRole('radio', { name: 'Work' })).toHaveAttribute('aria-checked', 'true');
    // A hand change shows Custom, which is otherwise not offered.
    await page.getByRole('checkbox', { name: /Show care handoffs/ }).check();
    await expect(view.getByRole('radio', { name: 'Custom' })).toHaveAttribute('aria-checked', 'true');
  });

  test('a weekday typed in another week is that week’s day, and the toast has Undo', async ({ page }) => {
    await openWeek(page);
    await page.getByRole('button', { name: /Next week/ }).click();
    await page.getByRole('button', { name: 'New event' }).first().click();
    await page.getByRole('textbox', { name: 'New event' }).fill('Sprint planning wed 14:00 to 15:00');
    await page.keyboard.press('Enter');
    await expect(page.getByText('Added Sprint planning · Wed 18 Nov 14:00')).toBeVisible();
    await expect(page.getByRole('group', { name: /^Sprint planning, 14:00 to 15:00/ })).toBeVisible();
    await page.getByRole('button', { name: 'Undo' }).click();
    await expect(page.getByRole('group', { name: /^Sprint planning, 14:00 to 15:00/ })).toHaveCount(0);
  });

  test('care handoffs are bars across the column, and a meeting keeps the column’s width', async ({ page }) => {
    await openWeek(page);
    const markers = page.getByTestId('handoff-marker');
    await expect(markers.first()).toBeVisible();
    const box = await markers.first().boundingBox();
    const day = await markers.first().evaluate((el) => el.closest('[data-day]')?.getBoundingClientRect().width ?? 0);
    expect((box?.width ?? 0) / day).toBeGreaterThan(0.9);
    const deep = await page.getByTestId('event-block').filter({ hasText: 'Deep work' }).first().boundingBox();
    const column = await page.locator('div[data-day="2026-11-09"]').boundingBox();
    expect((deep?.width ?? 0) / (column?.width ?? 1)).toBeGreaterThan(0.8);
  });
});

test.describe('phone', () => {
  test.use({ viewport: { width: 375, height: 812 } });

  test('the new-event sheet has Guests, big touch targets and a toast with Undo after Add', async ({ page }) => {
    await openSignedIn(page, '/calendar');
    const phone = page.getByTestId('calendar-phone');
    await expect(phone.getByTestId('strip-dots')).toHaveCount(7);
    await page.getByTestId('phone-tabs').getByRole('button', { name: 'New event' }).click();
    const sheet = page.getByRole('dialog', { name: 'New event' });
    await expect(sheet.getByTestId('new-guests')).toBeVisible();
    const close = await sheet.getByRole('button', { name: 'Close' }).boundingBox();
    expect(close?.width ?? 0).toBeGreaterThanOrEqual(44);
    expect(close?.height ?? 0).toBeGreaterThanOrEqual(44);
    for (const person of await sheet.getByRole('group', { name: 'For' }).getByRole('button').all()) {
      const box = await person.boundingBox();
      expect(box?.width ?? 0).toBeGreaterThanOrEqual(44);
      expect(box?.height ?? 0).toBeGreaterThanOrEqual(44);
    }
    await sheet.getByLabel('Title').fill('Dentist Tim Tue 15:30');
    await sheet.getByRole('button', { name: 'Add', exact: true }).click();
    // On a phone the title is one line and the day and time the next.
    await expect(page.getByTestId('toast')).toContainText(/Added Dentist\nTue\s\d+\s\w+\s15:30/);
    await page.getByRole('button', { name: 'Undo' }).click();
  });

  test('the week strip dots follow how busy a day is: not the same on every day', async ({ page }) => {
    await openSignedIn(page, '/calendar');
    await expect(page.getByTestId('calendar-phone').getByTestId('strip-dots')).toHaveCount(7);
    const counts = () => page.getByTestId('calendar-phone').getByTestId('strip-dots').evaluateAll((nodes) => nodes.map((n) => Number(n.getAttribute('data-count'))));
    await expect.poll(async () => new Set(await counts()).size).toBeGreaterThan(1);
  });
});
