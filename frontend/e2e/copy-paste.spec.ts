/**
 * @file copy-paste.spec.ts
 * @description Copy and paste of events on the seed's week: selecting Deep work and pressing Ctrl+C keeps it, a press on an empty Wednesday column and Ctrl+V makes a second Deep work there at the same time with an Undo, which removes the copy; "Copy" is in the event's right-click menu and in the shortcut sheet.
 */
import { expect, test, type APIRequestContext } from '@playwright/test';
import { openWeek, settledColumn } from './calendar-helpers';
import { adminToken } from './test-config';

test.use({ viewport: { width: 1440, height: 920 } });

const RANGE = '/api/calendar/range?from=2026-11-09&to=2026-11-23&tz=Europe/Amsterdam';
let seeded = new Set<string>();

async function deepWorkObjects(request: APIRequestContext, headers: { Authorization: string }): Promise<Set<string>> {
  const weeks: { instances: Array<{ object: string; summary: string }> } = await (await request.get(RANGE, { headers })).json();
  return new Set(weeks.instances.filter((i) => i.summary === 'Deep work').map((i) => i.object));
}

/** Every copy a test pasted is removed after it, so the next test on the same backend (one worker) starts from the seed's Deep work. */
test.beforeEach(async ({ request }) => {
  seeded = await deepWorkObjects(request, { Authorization: await adminToken(request) });
});

/** Waits until the server has `extra` copies more than the seed's: a paste shows at once and is written a moment later, and a copy that lands after the clean-up would stay for the next test. */
async function serverHasCopies(request: APIRequestContext, extra: number): Promise<void> {
  const headers = { Authorization: await adminToken(request) };
  await expect.poll(async () => (await deepWorkObjects(request, headers)).size - seeded.size).toBe(extra);
}

test.afterEach(async ({ request }) => {
  const headers = { Authorization: await adminToken(request) };
  for (const object of await deepWorkObjects(request, headers)) {
    if (seeded.has(object)) continue;
    const found = await request.get(`/api/calendar/objects/${object}`, { headers });
    if (found.ok()) await request.delete(`/api/calendar/events/${object}`, { headers: { ...headers, 'If-Match': ((await found.json()) as { etag: string }).etag } });
  }
});

test('Ctrl+C on a selected event and Ctrl+V on another day make a copy with Undo', async ({ page, request }) => {
  await openWeek(page, 'light', 'collapsed');
  const blocks = page.getByTestId('event-block').filter({ hasText: 'Deep work' });
  await expect(blocks).toHaveCount(1);
  await blocks.first().getByRole('button', { name: 'Deep work' }).click();
  await page.keyboard.press('Control+c');
  await expect(page.getByText(/Copied Deep work/)).toBeVisible();
  // The event card sits over the neighbouring columns: close it before aiming at one.
  await page.keyboard.press('Escape');

  // A press on an empty spot of Wednesday's column picks the day.
  const column = page.locator('div[data-day="2026-11-11"]');
  // Aimed once the grid has settled: a box read at once can be from before the week's opening scroll.
  const box = await settledColumn(page, '2026-11-11');
  await page.mouse.click(box.x + 10, box.y + 11 * (box.height / 24) + 10);
  await page.keyboard.press('Control+v');
  await expect(page.getByText(/Pasted Deep work/)).toBeVisible();
  await expect(blocks).toHaveCount(2);
  await expect(column.getByTestId('event-block').filter({ hasText: 'Deep work' })).toHaveCount(1);

  await page.getByRole('button', { name: 'Undo' }).click();
  await expect(blocks).toHaveCount(1);
  await serverHasCopies(request, 0);
});

test('Ctrl+V pastes at the empty slot that was clicked, on its day and at its time', async ({ page, request }) => {
  await openWeek(page, 'light', 'collapsed');
  const blocks = page.getByTestId('event-block').filter({ hasText: 'Deep work' });
  await blocks.first().getByRole('button', { name: 'Deep work' }).click();
  await page.keyboard.press('Control+c');
  await expect(page.getByText(/Copied Deep work/)).toBeVisible();
  // The event card sits over the neighbouring columns: close it before aiming at one.
  await page.keyboard.press('Escape');

  const column = page.locator('div[data-day="2026-11-12"]');
  // Aimed once the grid has settled: a box read at once can be from before the week's opening scroll.
  const box = await settledColumn(page, '2026-11-12');
  await page.mouse.click(box.x + 10, box.y + 10 * (box.height / 24) + 5);
  // The clicked spot is marked with its time.
  await expect(page.getByTestId('paste-spot')).toContainText('10:00');
  await page.keyboard.press('Control+v');
  await expect(page.getByText(/Pasted Deep work/)).toBeVisible();
  const pasted = column.getByTestId('event-block').filter({ hasText: 'Deep work' });
  await expect(pasted).toHaveCount(1);
  await expect(pasted).toContainText('10:00');
  await serverHasCopies(request, 1);
});

test('Copy is in the event menu', async ({ page }) => {
  await openWeek(page, 'light', 'collapsed');
  await page.getByTestId('event-block').filter({ hasText: 'Deep work' }).first().click({ button: 'right' });
  await page.getByRole('menuitem', { name: 'Copy' }).click();
  await expect(page.getByText(/Copied Deep work/)).toBeVisible();
  // The event card sits over the neighbouring columns: close it before aiming at one.
  await page.keyboard.press('Escape');
});

test('the shortcut sheet lists copy and paste', async ({ page }) => {
  await openWeek(page, 'light', 'collapsed');
  await page.keyboard.press('?');
  // The sheet groups its rows under a heading (Calendar), so the rows no longer repeat the prefix.
  await expect(page.getByText("Copy the selected event")).toBeVisible();
  await expect(page.getByText(/Paste the copied event/)).toBeVisible();
});

test('a copy pasted in another week lands once at the clicked slot, with the panel open or closed', async ({ page, request }) => {
  await openWeek(page, 'light', 'collapsed');
  const deepWork = page.getByTestId('event-block').filter({ hasText: 'Deep work' });
  await deepWork.first().getByRole('button', { name: 'Deep work' }).click();
  await page.keyboard.press('Control+c');
  await expect(page.getByText(/Copied Deep work/)).toBeVisible();
  // The event card sits over the neighbouring columns: close it before aiming at one.
  await page.keyboard.press('Escape');

  await page.getByRole('button', { name: /Next week/ }).click();
  await expect(deepWork).toHaveCount(0);
  const thursday = page.locator('div[data-day="2026-11-19"]');
  // Aimed once the grid has settled: a box read at once can be from before the week's opening scroll.
  const box = await settledColumn(page, '2026-11-19');
  // The panel still shows the first week's event: the press on the empty slot is the target, not the original.
  await page.mouse.click(box.x + 10, box.y + 14 * (box.height / 24) + 5);
  await expect(page.getByTestId('paste-spot')).toContainText('14:00');
  await page.keyboard.press('Control+v');
  await expect(page.getByText(/Pasted Deep work/)).toBeVisible();
  await expect(thursday.getByTestId('event-block').filter({ hasText: 'Deep work' })).toHaveCount(1);
  await expect(deepWork).toHaveCount(1);

  // Closed panel: Escape twice, press another slot, paste again: one more copy there.
  await page.keyboard.press('Escape');
  await page.keyboard.press('Escape');
  await expect(page.getByTestId('side-panel')).toHaveCount(0);
  const friday = page.locator('div[data-day="2026-11-20"]');
  // Aimed once the grid has settled: a box read at once can be from before the week's opening scroll.
  const fridayBox = await settledColumn(page, '2026-11-20');
  await page.mouse.click(fridayBox.x + 10, fridayBox.y + 16 * (fridayBox.height / 24) + 5);
  await page.keyboard.press('Control+v');
  await expect(friday.getByTestId('event-block').filter({ hasText: 'Deep work' })).toHaveCount(1);
  await expect(deepWork).toHaveCount(2);

  // The first week has its one Deep work and nothing more.
  await page.getByRole('button', { name: /Previous week/ }).click();
  await expect(deepWork).toHaveCount(1);
  await serverHasCopies(request, 2);
});

test('nothing is open with nothing selected, and an event opens its card without moving the week', async ({ page }) => {
  await openWeek(page, 'light', 'collapsed');
  await expect(page.getByTestId('event-card')).toHaveCount(0);
  await expect(page.getByTestId('side-panel')).toHaveCount(0);
  const column = page.locator('div[data-day="2026-11-10"]');
  const before = (await column.boundingBox())?.width ?? 0;
  await page.getByTestId('event-block').filter({ hasText: 'Deep work' }).first().getByRole('button', { name: 'Deep work' }).click();
  await expect(page.getByTestId('event-card')).toBeVisible();
  await page.keyboard.press('Escape');
  await expect(page.getByTestId('event-card')).toHaveCount(0);
  await expect.poll(async () => Math.round((await column.boundingBox())?.width ?? 0)).toBe(Math.round(before));
});
