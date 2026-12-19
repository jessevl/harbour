/**
 * @file calendar-grid-labels.spec.ts
 * @description The calendar on the seeded week at 1440x900: the paste-target marker of a drag-create is gone once the event is created or the popover is dismissed, the period label picks the form that fits (never cut mid-word), the first hour label is fully visible, care handoffs are bars across the column in who does them and a month day's care glyph, an event in another zone says its own clock on the summary card outside "More", and guests show free/busy (opened from the card's guests row) only where the household knows it.
 */
import { expect, test } from '@playwright/test';
import { backToSeed, dragNewEvent, openWeek, settledColumn, unique } from './calendar-helpers';

// The events these tests make are taken away after each, so none covers or crowds a later spec's slot.
test.afterEach(async ({ request }) => backToSeed(request));

test.use({ viewport: { width: 1440, height: 900 } });

test('no dashed marker stays after a drag-created event', async ({ page }) => {
  await openWeek(page, 'light', 'collapsed');
  await dragNewEvent(page, '2026-11-12', 15, 16, unique('Dragged'));
  await expect(page.getByTestId('paste-spot')).toHaveCount(0);
  await expect(page.getByTestId('drag-ghost')).toHaveCount(0);
});

test('Escape drops the slot and its marker', async ({ page }) => {
  await openWeek(page, 'light', 'collapsed');
  const box = await settledColumn(page, '2026-11-12');
  const y = (h: number) => box.y + h * (box.height / 24);
  await page.mouse.move(box.x + box.width / 2, y(11));
  await page.mouse.down();
  await page.mouse.move(box.x + box.width / 2, y(12), { steps: 6 });
  await page.mouse.up();
  await expect(page.getByRole('dialog', { name: 'New event' })).toBeVisible();
  await page.keyboard.press('Escape');
  await expect(page.getByRole('dialog', { name: 'New event' })).toHaveCount(0);
  await expect(page.getByTestId('paste-spot')).toHaveCount(0);
  await expect(page.getByTestId('drag-ghost')).toHaveCount(0);
  // A plain press still holds the paste target, and Escape clears it.
  await page.mouse.click(box.x + box.width / 2, y(10));
  await expect(page.getByTestId('paste-spot')).toHaveCount(1);
  await page.keyboard.press('Escape');
  await expect(page.getByTestId('paste-spot')).toHaveCount(0);
});

test('the period label is whole: the full form at 1440, a shorter one when narrow, never an ellipsis', async ({ page }) => {
  await openWeek(page, 'light', 'collapsed');
  await page.getByRole('button', { name: 'Next week' }).click();
  await page.getByRole('button', { name: 'Previous week' }).click();
  const label = page.getByRole('group', { name: 'Period' }).locator('[aria-live]');
  await expect(label).toHaveText('9 to 15 November 2026');
  expect(await label.evaluate((e) => (e.firstElementChild?.getBoundingClientRect().width ?? 999) <= e.clientWidth)).toBe(true);
  await page.getByRole('button', { name: 'Next week' }).click();
  await page.getByRole('button', { name: 'Next week' }).click();
  await page.getByRole('button', { name: 'Next week' }).click();
  await expect(label).toHaveText('30 November to 6 December 2026');
  expect(await label.evaluate((e) => (e.firstElementChild?.getBoundingClientRect().width ?? 999) <= e.clientWidth)).toBe(true);
  await page.setViewportSize({ width: 1000, height: 900 });
  await expect(label).not.toHaveText('30 November to 6 December 2026');
  await expect(label).toHaveText(/^30 Nov – 6 Dec( 2026)?$/);
  expect(await label.evaluate((e) => (e.firstElementChild?.getBoundingClientRect().width ?? 999) <= e.clientWidth)).toBe(true);
});

test('the 07:00 label is fully under the all-day row', async ({ page }) => {
  await openWeek(page, 'light', 'collapsed');
  await expect(page.getByTestId('hours')).toBeVisible();
  await expect
    .poll(async () => {
      const gap = await page.evaluate(() => {
        const hours = document.querySelector('[data-testid="hours"]');
        const label = [...(hours?.querySelectorAll('span.font-mono') ?? [])].find((e) => e.textContent === '07:00');
        const stuck = hours?.previousElementSibling?.getBoundingClientRect().bottom ?? 0;
        return label ? label.getBoundingClientRect().top - stuck : -99;
      });
      return gap >= 4;
    })
    .toBe(true);
});

test('care handoffs are bars across the column in who does them, at full colour', async ({ page }) => {
  // A handoff is a bar across its day column in the colour of who does it, with one line of text.
  await openWeek(page, 'light', 'collapsed');
  const marker = page.getByTestId('handoff-marker').first();
  await expect(marker).toBeVisible();
  const box = await marker.boundingBox();
  const day = await marker.evaluate((el) => el.closest('[data-day]')?.getBoundingClientRect().width ?? 0);
  expect((box?.width ?? 0) / day).toBeGreaterThan(0.9);
  expect(Number(await marker.evaluate((e) => getComputedStyle(e).opacity))).toBe(1);
  await expect(marker).toHaveText(/^(Drop off|Pick up) .+ · .+$/);
});

test('the month has no handoff text lines, only a care glyph that opens the day', async ({ page }) => {
  await openWeek(page, 'light', 'collapsed');
  await page.getByRole('button', { name: /^View/ }).click();
  await page.getByRole('menuitemradio', { name: 'Month' }).click();
  await expect(page.getByText(/\d+ handoffs?$/)).toHaveCount(0);
  const glyph = page.getByRole('button', { name: /\d+ handoffs?, open the day/ }).first();
  await expect(glyph).toBeVisible();
  await glyph.click();
  await expect(page.getByRole('dialog', { name: /^Everything on / })).toBeVisible();
});

test("an event in New York says both clocks in its panel, and its zone is outside More", async ({ page }) => {
  await openWeek(page, 'light', 'collapsed');
  const name = unique('NY');
  await page.getByRole('button', { name: 'New event' }).first().click();
  await page.getByRole('textbox', { name: 'New event' }).fill(`${name} Fri 9:00 to 10:00 New York time`);
  await page.keyboard.press('Enter');
  await page.getByRole('group', { name: new RegExp(`^${name}, 15:00 to 16:00`) }).getByRole('button').first().click();
  const panel = page.getByTestId('event-card');
  // The summary card says the local time on its When line and the event's own clock on the line under it.
  await expect(panel.getByTestId('card-when')).toContainText('15:00–16:00');
  await expect(panel.getByTestId('card-zone')).toHaveText('09:00–10:00 New York');
  // Not behind "More": the zone line is there in the card, which has not grown into the sheet.
  await expect(panel.getByRole('button', { name: /^More options/ })).toBeVisible();
  await expect(page.getByTestId('side-panel')).toHaveCount(0);
});

test('guests: household members show free and busy, an outside guest gets one quiet line', async ({ page }) => {
  await openWeek(page, 'light', 'collapsed');
  await page.goto('/calendar?date=2026-12-08');
  await page.getByRole('group', { name: /^Planning with Mila and Koos/ }).getByRole('button').first().click();
  // The summary card lists the guests on one row; pressing it opens the guests in place, with their free and busy.
  await page.getByTestId('event-card').getByTestId('card-guests').click();
  const guests = page.getByTestId('guests');
  await expect(guests.getByTestId('free-busy')).toBeVisible();
  await expect(guests.getByTestId('free-busy')).toContainText('Mila');
  await expect(guests.getByTestId('guest-busy-note')).toHaveText('Free/busy is known only for people in your household');
  await expect(guests.getByRole('list', { name: 'Guest answers' })).toContainText('Accepted');
});
