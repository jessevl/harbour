/**
 * @file allday-quick-add.spec.ts
 * @description Quick add in the all-day row against the real seeded backend: a click on an empty part of a cell makes a one-day all-day event, a drag across cells makes one over those days (the dashed ghost says the days, the popover has no hours), Escape removes the ghost, and More options opens the full panel with no time (an Add time chip).
 */
import { expect, test, type APIRequestContext } from '@playwright/test';
import { openWeek, unique } from './calendar-helpers';
import { adminToken } from './test-config';

test.describe.configure({ mode: 'serial' });
test.use({ viewport: { width: 1440, height: 900 } });

// The events these tests make would stay in the week other specs count (the status line says "24 events"), so every object the seed did not have is removed at the end.
const WEEK = '/api/calendar/range?from=2026-11-09&to=2026-11-16&tz=Europe/Amsterdam';
async function weekObjects(request: APIRequestContext): Promise<string[]> {
  const week: { instances: Array<{ object: string }> } = await (await request.get(WEEK, { headers: { Authorization: await adminToken(request) } })).json();
  return [...new Set(week.instances.map((instance) => instance.object))];
}
let seeded: string[] = [];
test.beforeAll(async ({ request }) => {
  seeded = await weekObjects(request);
});
test.afterAll(async ({ request }) => {
  const headers = { Authorization: await adminToken(request) };
  for (const object of await weekObjects(request)) {
    if (seeded.includes(object)) continue;
    const stored = await request.get(`/api/calendar/objects/${object}`, { headers });
    if (stored.ok()) await request.delete(`/api/calendar/events/${object}`, { headers: { ...headers, 'If-Match': ((await stored.json()) as { etag: string }).etag } });
  }
});

const cellOf = (page: import('@playwright/test').Page, day: string) => page.locator(`[data-allday-day="${day}"]`);

async function dragDays(page: import('@playwright/test').Page, from: string, to: string): Promise<void> {
  const a = await cellOf(page, from).boundingBox();
  const b = await cellOf(page, to).boundingBox();
  if (!a || !b) throw new Error('the all-day cells are not on screen');
  // The empty bottom corner of a cell, clear of the chips.
  await page.mouse.move(a.x + a.width - 6, a.y + a.height - 5);
  await page.mouse.down();
  await page.mouse.move(b.x + b.width - 6, b.y + b.height - 5, { steps: 5 });
  await page.mouse.up();
}

test('a drag across three cells makes an all-day event over those days', async ({ page }) => {
  await openWeek(page);
  const name = unique('Camp');
  await dragDays(page, '2026-11-11', '2026-11-13');
  await expect(page.getByTestId('drag-ghost')).toHaveText('Wed 11 – Fri 13 Nov');
  const popover = page.getByRole('dialog', { name: 'New event' });
  await expect(popover).toContainText('Wed 11 – Fri 13 Nov');
  await popover.getByRole('textbox', { name: 'Title' }).fill(name);
  await popover.getByRole('textbox', { name: 'Title' }).press('Enter');
  await expect(popover).toHaveCount(0);
  const allDay = page.getByRole('group', { name: 'All day', exact: true });
  for (const day of ['2026-11-11', '2026-11-12', '2026-11-13']) await expect(cellOf(page, day).getByText(name)).toBeVisible();
  await expect(cellOf(page, '2026-11-14').getByText(name)).toHaveCount(0);
  await expect(allDay.getByText(name)).toHaveCount(3);
});

test('a click on an empty cell makes a one-day event, and Escape drops the ghost', async ({ page }) => {
  await openWeek(page);
  const name = unique('Day off');
  const box = await cellOf(page, '2026-11-15').boundingBox();
  if (!box) throw new Error('the cell is not on screen');
  await page.mouse.click(box.x + box.width - 6, box.y + box.height - 5);
  await expect(page.getByTestId('drag-ghost')).toHaveText('Sun 15 Nov');
  await page.keyboard.press('Escape');
  await expect(page.getByTestId('drag-ghost')).toHaveCount(0);
  await page.mouse.click(box.x + box.width - 6, box.y + box.height - 5);
  const popover = page.getByRole('dialog', { name: 'New event' });
  await popover.getByRole('textbox', { name: 'Title' }).fill(name);
  await popover.getByRole('button', { name: /^Save/ }).click();
  await expect(cellOf(page, '2026-11-15').getByText(name)).toBeVisible();
  await expect(page.getByRole('group', { name: 'All day', exact: true }).getByText(name)).toHaveCount(1);
});

test('More options opens the full panel with no time (an Add time chip) and both days', async ({ page }) => {
  await openWeek(page);
  await dragDays(page, '2026-11-10', '2026-11-11');
  await page.getByRole('dialog', { name: 'New event' }).getByRole('button', { name: 'More options' }).click();
  const panel = page.getByRole('form', { name: 'New event, all details' });
  await expect(panel).toContainText('Tue 10 Nov');
  await expect(panel).toContainText('Wed 11 Nov');
  await expect(panel.getByRole('button', { name: 'Add time' })).toBeVisible();
});
