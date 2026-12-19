/**
 * @file time-zones.spec.ts
 * @description Time zones on the seed's week: a second time zone chosen in the View menu's picker (the label on the grid reopens it, with Remove) adds a second hours gutter named by its short name; an event's Zone row moves it to another zone, keeping its clock time (14:00 stays 14:00, now New York, 20:00 here), and the change survives a reload. Everything is put back.
 */
import { expect, test, type Route } from '@playwright/test';
import { dragNewEvent, growCard, openWeek, unique } from './calendar-helpers';

test.use({ viewport: { width: 1440, height: 920 } });

test('a second time zone adds a gutter', async ({ page }) => {
  await openWeek(page);
  await expect(page.getByTestId('second-zone-name')).toHaveCount(0);
  await expect(page.getByTestId('calendar-pane').getByLabel('Second time zone')).toHaveCount(0);
  await page.getByRole('button', { name: /^View/ }).click();
  await page.getByRole('menuitem', { name: 'Second time zone…' }).click();
  await page.getByTestId('zone-picker').getByLabel('Second time zone', { exact: true }).fill('America/New_York');
  await expect(page.getByTestId('second-zone-name')).toContainText('EST');
  await expect(page.getByTestId('second-zone-hour').nth(9)).toHaveText('03:00');
  await page.getByTestId('second-zone-name').click();
  await page.getByTestId('zone-picker').getByRole('button', { name: 'Remove' }).click();
  await expect(page.getByTestId('second-zone-name')).toHaveCount(0);
});

test('an event can be put in another zone and shows both clocks', async ({ page }) => {
  await openWeek(page);
  const title = unique('Zone');
  await dragNewEvent(page, '2026-11-12', 14, 15, title);
  await page.getByTestId('event-block').filter({ hasText: title }).first().getByRole('button', { name: title }).click();
  // The Zone row sits under "More options": the card grows into the sheet.
  await growCard(page);
  const row = page.getByTestId('zone-row');
  await expect(row).toContainText('Same as the household');
  await row.getByLabel('Time zone').fill('America/New_York');
  // Once the zone differs from the household's, the Zone row leaves "More options" and the time row says both ranges.
  await expect(page.getByTestId('zone-range')).toHaveText('14:00–15:00 New York · 20:00–21:00 here');
  await expect(page.getByTestId('zone-row').getByLabel('Time zone')).toHaveValue(/New York/);
  await expect(page.getByText('Saved', { exact: true }).first()).toBeVisible();
  await page.reload();
  await page.getByTestId('event-block').filter({ hasText: title }).first().getByRole('button', { name: title }).click();
  // The compact card says the local time on its When line and the event's own zone on the line under it.
  await expect(page.getByTestId('card-when')).toContainText('20:00–21:00');
  await expect(page.getByTestId('card-zone')).toContainText('14:00–15:00 New York');
  await page.getByRole('button', { name: 'Delete event' }).click();
});
test("a new event's sheet keeps the field being edited when the server answers the create", async ({ page }) => {
  await openWeek(page);
  // The create is held until the person is in the Time zone field: when the server's answer gives the event its real id, the sheet stayed
  // open but was drawn again, the field lost the focus and what was typed went nowhere (the zone pick of the test above was lost this way).
  let held: Route | undefined;
  await page.route('**/api/calendar/events', async (route) => {
    if (route.request().method() === 'POST' && !held) held = route;
    else await route.fallback();
  });
  const title = unique('Zone');
  await dragNewEvent(page, '2026-11-12', 14, 15, title);
  await expect.poll(() => held !== undefined).toBe(true);
  await page.getByTestId('event-block').filter({ hasText: title }).first().getByRole('button', { name: title }).click();
  await growCard(page);
  const field = page.getByTestId('zone-row').getByLabel('Time zone');
  await field.click();
  const answered = page.waitForResponse((r) => r.request().method() === 'POST' && r.url().endsWith('/api/calendar/events'));
  await held?.fallback();
  expect((await answered).status()).toBe(201);
  await expect(field).toBeFocused();
  await page.keyboard.type('America/New_York');
  await expect(page.getByTestId('zone-range')).toHaveText('14:00–15:00 New York · 20:00–21:00 here');
  await page.getByRole('button', { name: 'Delete event' }).click();
});

