/**
 * @file calendar-zone-drag.spec.ts
 * @description The calendar at 1440x900 with real mouse events: an event with its own time zone (New York) is moved to another day and its end dragged to another day, and each writes a PATCH in New York time; the viewed week and view stay in the address across a reload; the Work view says what it shows when its week is empty; opening an event keeps the pane and the bar's labels.
 */
import { expect, test } from '@playwright/test';
import { backToSeed, openWeek, settledColumn, unique } from './calendar-helpers';

// The events these tests make are taken away after each, so none covers or crowds a later spec's slot.
test.afterEach(async ({ request }) => backToSeed(request));

test.use({ viewport: { width: 1440, height: 900 } });

async function newYorkEvent(page: import('@playwright/test').Page, name: string) {
  await page.getByRole('button', { name: 'New event' }).first().click();
  await page.getByRole('textbox', { name: 'New event' }).fill(`${name} Tue 9:00 to 10:00 New York time`);
  await page.keyboard.press('Enter');
  const block = page.locator(`[data-editable][aria-label^="${name}, 15:00 to 16:00"]`);
  await expect(block).toBeVisible();
  return block;
}

test('a New York event is moved to another day with the mouse, and the write is in New York time', async ({ page }) => {
  await openWeek(page, 'light', 'collapsed');
  const name = unique('NYmove');
  const block = await newYorkEvent(page, name);
  const patch = page.waitForRequest((r) => r.method() === 'PATCH' && r.url().includes('/api/calendar/events/'));
  const box = await block.boundingBox();
  const to = await settledColumn(page, '2026-11-12');
  if (!box) throw new Error('no block');
  await page.mouse.move(box.x + box.width / 2, box.y + box.height / 2);
  await page.mouse.down();
  await page.mouse.move(to.x + to.width / 2, box.y + box.height / 2, { steps: 12 });
  await page.mouse.up();
  const body = (await patch).postData() ?? '';
  expect(body).toContain('"tzid":"America/New_York"');
  expect(body).toContain('2026-11-12T09:00:00');
  await expect(page.getByRole('group', { name: new RegExp(`^${name}, 15:00 to 16:00`) })).toHaveCount(1);
});

test('the end of a New York event dragged to another day is written, and nothing is left stretched', async ({ page }) => {
  await openWeek(page, 'light', 'collapsed');
  const name = unique('NYend');
  const block = await newYorkEvent(page, name);
  const patch = page.waitForRequest((r) => r.method() === 'PATCH' && r.url().includes('/api/calendar/events/'));
  const box = await block.boundingBox();
  const to = await settledColumn(page, '2026-11-12');
  if (!box) throw new Error('no block');
  await page.mouse.move(box.x + box.width / 2, box.y + box.height - 4);
  await page.mouse.down();
  await page.mouse.move(to.x + to.width / 2, box.y + box.height - 4, { steps: 12 });
  await page.mouse.up();
  const body = (await patch).postData() ?? '';
  expect(body).toContain('"end"');
  expect(body).toContain('2026-11-12T10:00:00');
  await expect(page.getByTestId('resize-live')).toHaveCount(0);
});

test('the week and the view stay in the address, across a reload', async ({ page }) => {
  await openWeek(page);
  await page.getByRole('button', { name: 'Next week' }).first().click().catch(async () => page.keyboard.press('ArrowRight'));
  await expect(page).toHaveURL(/date=2026-11-16/);
  await expect(page).toHaveURL(/view=week/);
  await page.reload();
  await expect(page.getByTestId('status-line')).toBeVisible();
  await expect(page.locator('div[data-day="2026-11-16"]')).toHaveCount(1);
});

test('the Work view says what it shows when the week is empty', async ({ page }) => {
  await openWeek(page);
  await page.getByRole('radio', { name: 'Work' }).click();
  await expect(page.getByTestId('work-empty')).toContainText('Work shows your work calendars');
});

test('opening an event keeps the pane and the labels of the view choice at 1440', async ({ page }) => {
  await openWeek(page);
  await page.getByRole('group', { name: /^Deep work/ }).getByRole('button').first().click();
  await expect(page.getByTestId('event-panel')).toBeVisible();
  await expect(page.getByRole('checkbox', { name: 'Jelle' })).toBeVisible();
  await expect(page.getByRole('radio', { name: 'Everything' })).toContainText('Everything');
});
