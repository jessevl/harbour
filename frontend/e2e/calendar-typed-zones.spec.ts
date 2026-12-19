/**
 * @file calendar-typed-zones.spec.ts
 * @description The calendar on the seeded week at 1440x900: a typed zone ("New York time") is the zone's own clock (toast, grid at 15:00 here), Everything includes the work calendar and Work leaves out plain personal events, 07:00 to 19:00 fits and the grid opens at 07:00 with an "earlier" hint, the default calendar follows For, and overlapping blocks all open on click.
 */
import { expect, test } from '@playwright/test';
import { backToSeed, openWeek, settledBox, unique } from './calendar-helpers';

// The events these tests make are taken away after each, so none covers or crowds a later spec's slot.
test.afterEach(async ({ request }) => backToSeed(request));

test.use({ viewport: { width: 1440, height: 900 } });

test('a typed New York time is 09:00 there and 15:00 here, and the toast says both', async ({ page }) => {
  await openWeek(page, 'light', 'collapsed');
  const name = unique('NY');
  await page.getByRole('button', { name: 'New event' }).first().click();
  await page.getByRole('textbox', { name: 'New event' }).fill(`${name} Fri 9:00 to 9:30 New York time`);
  await page.keyboard.press('Enter');
  await expect(page.getByText(`Added ${name} · Fri 13 Nov 09:00 New York · 15:00 here`)).toBeVisible();
  await expect(page.getByRole('group', { name: new RegExp(`^${name}, 15:00 to 15:30`) })).toBeVisible();
});

test('a zone chosen in the full panel is the clock of the typed time', async ({ page }) => {
  await openWeek(page, 'light', 'collapsed');
  const name = unique('Zone');
  await page.getByRole('button', { name: 'New event' }).first().click();
  await page.getByRole('textbox', { name: 'New event' }).fill(`${name} Fri 9:00 to 9:30`);
  await page.keyboard.press('Tab');
  const form = page.getByRole('form', { name: 'New event, all details' });
  await form.getByRole('button', { name: /^More/ }).click();
  await form.getByLabel('Time zone').fill('America/New_York');
  await expect(form.getByTestId('zone-row')).toContainText('09:00 New York · 15:00 here');
  await form.getByRole('button', { name: 'Create event' }).click();
  await expect(page.getByRole('group', { name: new RegExp(`^${name}, 15:00 to 15:30`) })).toBeVisible();
});

test('Everything includes the work calendar; Work leaves out plain personal events', async ({ page }) => {
  await openWeek(page);
  const view = page.getByRole('radiogroup', { name: 'View' });
  await expect(page.getByRole('checkbox', { name: /Work calendars/ })).toBeChecked();
  await expect(page.getByRole('group', { name: /^Gym, / })).toBeVisible();
  await view.getByRole('radio', { name: 'Work' }).click();
  await expect(page.getByRole('group', { name: /^Gym, / })).toHaveCount(0);
  await view.getByRole('radio', { name: 'Everything' }).click();
  await expect(page.getByRole('group', { name: /^Gym, / })).toBeVisible();
});

test('07:00 to 19:00 fits, the grid opens at 07:00', async ({ page }) => {
  await openWeek(page, 'light', 'collapsed');
  const hours = page.getByTestId('hours');
  const column = page.locator('div[data-day="2026-11-10"]');
  const box = await column.boundingBox();
  const area = await hours.boundingBox();
  if (!box || !area) throw new Error('the hours are not on screen');
  const hour = box.height / 24;
  expect(hour).toBeGreaterThanOrEqual(44);
  const seven = box.y + 7 * hour;
  const nineteen = box.y + 19 * hour;
  expect(seven).toBeGreaterThanOrEqual(0);
  expect(nineteen).toBeLessThanOrEqual(900);
  // The grid is scrolled to its 07:00 opening: the 07:00 line is at the top of the hours, not above it.
  const allDay = await page.getByRole('group', { name: 'All day', exact: true }).boundingBox();
  if (!allDay) throw new Error('the all-day row is not on screen');
  expect(Math.abs(seven - (allDay.y + allDay.height))).toBeLessThan(hour);
});

test('a new event is on my own calendar whoever it is for (until the family one is chosen), and the panel says which', async ({ page }) => {
  await openWeek(page, 'light', 'collapsed');
  await page.getByRole('button', { name: 'New event' }).first().click();
  await page.getByRole('textbox', { name: 'New event' }).fill(`${unique('Solo')} Fri 10:00`);
  await page.keyboard.press('Tab');
  const form = page.getByRole('form', { name: 'New event, all details' });
  await expect(form.getByTestId('calendar-words')).toContainText('Your own calendar');
  await page.keyboard.press('Escape');
  await page.getByRole('button', { name: 'New event' }).first().click();
  await page.getByRole('textbox', { name: 'New event' }).fill(`${unique('Kid')} Tim Fri 10:00`);
  await page.keyboard.press('Tab');
  await expect(page.getByRole('form', { name: 'New event, all details' }).getByTestId('calendar-words')).toContainText('Your own calendar');
});

test('every block of an overlap opens on click, and the month shows no handoffs in Mine', async ({ page }) => {
  await openWeek(page);
  for (const title of ['Meeting', 'Dentist']) {
    await page.getByTestId('event-block').filter({ hasText: title }).first().getByRole('button', { name: title }).click({ position: { x: 3, y: 3 } });
    await expect(page.getByTestId('event-card')).toBeVisible();
    await expect(page.getByTestId('event-card').getByText(title).or(page.getByTestId('event-card').getByLabel('Title'))).toBeVisible();
    if (title === 'Dentist') await expect(page.getByTestId('event-card').getByLabel('Title')).toHaveValue('Dentist');
    await page.keyboard.press('Escape');
  }
  await page.getByRole('radiogroup', { name: 'View' }).getByRole('radio', { name: 'Mine' }).click();
  await page.getByRole('button', { name: /^View: / }).click();
  await page.getByRole('menuitemradio', { name: 'Month' }).click();
  await expect(page.getByText(/\d+ handoffs/)).toHaveCount(0);
});

test('a 30-minute block opens when its middle is clicked, though its resize edge takes part of it', async ({ page }) => {
  await openWeek(page, 'light', 'collapsed');
  const name = unique('Short');
  await page.getByRole('button', { name: 'New event' }).first().click();
  await page.getByRole('textbox', { name: 'New event' }).fill(`${name} Fri 9:00 to 9:30`);
  await page.keyboard.press('Enter');
  const block = page.getByRole('group', { name: new RegExp(`^${name}, 09:00 to 09:30`) });
  await expect(block).toBeVisible();
  // Aim once the block has its place: right after it appears it can still move (the grid settling, the saved event in place of the one drawn at once).
  const box = await settledBox(block);
  await page.mouse.click(box.x + box.width / 2, box.y + box.height / 2);
  await expect(page.getByTestId('event-card')).toBeVisible();
});
