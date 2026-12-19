/**
 * @file event-drag.spec.ts
 * @description Moving and resizing blocks on the seed's week: dragging a block to another day and time shows the dashed slot and the server has the new start and end after a reload; the bottom edge changes the end with the mouse and with ArrowDown; an occurrence of a repeating event asks where the change goes and "Only this event" moves that occurrence alone; Cancel puts the block back; read-only blocks, dinners and all-day items cannot be dragged; and dragging out a new event on an empty column still works.
 */
import { expect, test, type APIRequestContext, type Browser, type Locator, type Page } from '@playwright/test';
import { dragNewEvent, openWeek, settledColumn, unique } from './calendar-helpers';
import { adminToken, STORAGE_STATE } from './test-config';

test.use({ viewport: { width: 1440, height: 920 } });

const WEEK = '/api/calendar/range?from=2026-11-09&to=2026-11-30&tz=Europe/Amsterdam';
const made: string[] = [];

interface Wall {
  dateTime: string;
}
interface Made {
  name: string;
  id: string;
}

/** Makes an event on the Family calendar through the API, 09:00 to 10:00 on `day` (a Saturday of the seed's week by default). */
async function makeEvent(request: APIRequestContext, over: { rrule?: string; day?: string } = {}): Promise<Made> {
  const headers = { Authorization: await adminToken(request) };
  const week: { instances: Array<{ summary: string; collection: string }> } = await (await request.get(WEEK, { headers })).json();
  const home = week.instances.find((instance) => instance.summary === 'Deep work')?.collection;
  if (!home) throw new Error('Deep work is not in the seeded week');
  const name = unique('Drag');
  const day = over.day ?? '2026-11-14';
  const response = await request.post('/api/calendar/events', {
    headers,
    data: { collection: home, event: { summary: name, start: { dateTime: `${day}T09:00:00`, tzid: 'Europe/Amsterdam' }, end: { dateTime: `${day}T10:00:00`, tzid: 'Europe/Amsterdam' }, ...(over.rrule ? { rrule: over.rrule } : {}) } },
  });
  expect(response.status()).toBe(201);
  const id = ((await response.json()) as { object: { id: string } }).object.id;
  made.push(id);
  return { name, id };
}

test.afterEach(async ({ request }) => {
  const headers = { Authorization: await adminToken(request) };
  for (const id of made.splice(0)) {
    const object = await request.get(`/api/calendar/objects/${id}`, { headers });
    if (!object.ok()) continue;
    await request.delete(`/api/calendar/events/${id}`, { headers: { ...headers, 'If-Match': ((await object.json()) as { etag: string }).etag } });
  }
});

/** The event's start and end as the server holds them (wall times). */
async function serverTimes(request: APIRequestContext, id: string): Promise<{ start: string; end: string }> {
  const headers = { Authorization: await adminToken(request) };
  const object = (await (await request.get(`/api/calendar/objects/${id}`, { headers })).json()) as { master: { start: Wall; end: Wall } };
  return { start: object.master.start.dateTime.slice(0, 16), end: object.master.end.dateTime.slice(0, 16) };
}

/** A fresh page on the week (the session token cannot outlive the first page's pinned clock, so a reload would sign out): what it shows came from the server. */
async function reopened(browser: Browser): Promise<{ page: Page; close: () => Promise<void> }> {
  const context = await browser.newContext({ storageState: STORAGE_STATE, viewport: { width: 1440, height: 920 } });
  const page = await context.newPage();
  await openWeek(page, 'light', 'collapsed');
  return { page, close: () => context.close() };
}

const blockOf = (page: Page, name: string) => page.getByRole('group', { name: new RegExp(`^${name}, `) });
const column = (page: Page, day: string) => page.locator(`div[data-day="${day}"]`);

/** Where `minutes` after midnight is in a day's column on screen. */
async function pointAt(page: Page, day: string, minutes: number): Promise<{ x: number; y: number }> {
  const box = await settledColumn(page, day);
  return { x: box.x + box.width / 2, y: box.y + (minutes / 60) * (box.height / 24) };
}

/** Picks a block up by its middle and carries it to `minutes` of `day` (the block's top lands there), stopping short of the drop. */
async function carry(page: Page, block: Locator, day: string, minutes: number): Promise<void> {
  await settledColumn(page, day);
  const box = await block.boundingBox();
  if (!box) throw new Error('the block is not on screen');
  const grab = box.height / 2;
  await page.mouse.move(box.x + box.width / 2, box.y + grab);
  await page.mouse.down();
  const to = await pointAt(page, day, minutes);
  await page.mouse.move(to.x, to.y + grab, { steps: 12 });
  await page.mouse.move(to.x, to.y + grab + 1, { steps: 2 });
}

test('dragging a block to another day and time shows the dashed slot, and the server has the new start and end after a reload', async ({ page, browser, request }) => {
  const { name, id } = await makeEvent(request);
  await openWeek(page, 'light', 'collapsed');
  await carry(page, blockOf(page, name), '2026-11-10', 14 * 60);
  const slot = page.getByTestId('move-slot');
  await expect(slot).toBeVisible();
  await expect(slot).toHaveText('14:00 to 15:00');
  await expect(column(page, '2026-11-10').getByTestId('move-slot')).toHaveCount(1);
  await page.mouse.up();
  await expect(slot).toHaveCount(0);
  await expect(column(page, '2026-11-10').getByRole('group', { name: new RegExp(`^${name}, 14:00 to 15:00`) })).toBeVisible();
  await expect(column(page, '2026-11-14').getByRole('group', { name: new RegExp(`^${name}, `) })).toHaveCount(0);
  await expect.poll(() => serverTimes(request, id)).toEqual({ start: '2026-11-10T14:00', end: '2026-11-10T15:00' });
  const again = await reopened(browser);
  await expect(column(again.page, '2026-11-10').getByRole('group', { name: new RegExp(`^${name}, 14:00 to 15:00`) })).toBeVisible();
  await again.close();
});

test('Escape during a drag puts nothing anywhere', async ({ page, request }) => {
  const { name, id } = await makeEvent(request);
  await openWeek(page, 'light', 'collapsed');
  await carry(page, blockOf(page, name), '2026-11-10', 14 * 60);
  await expect(page.getByTestId('move-slot')).toBeVisible();
  await page.keyboard.press('Escape');
  await page.mouse.up();
  await expect(page.getByTestId('move-slot')).toHaveCount(0);
  await expect(column(page, '2026-11-14').getByRole('group', { name: new RegExp(`^${name}, 09:00 to 10:00`) })).toBeVisible();
  expect(await serverTimes(request, id)).toEqual({ start: '2026-11-14T09:00', end: '2026-11-14T10:00' });
});

test('the bottom edge changes the end: it shows on hover, the new end shows while dragging, and the server has it after a reload', async ({ page, browser, request }) => {
  const { name, id } = await makeEvent(request);
  await openWeek(page, 'light', 'collapsed');
  const block = blockOf(page, name);
  const handle = block.getByTestId('resize-handle');
  await expect(handle).toHaveCSS('opacity', '0');
  await block.hover();
  await expect(handle).toHaveCSS('opacity', '1');
  const box = await handle.boundingBox();
  if (!box) throw new Error('the handle is not on screen');
  await page.mouse.move(box.x + box.width / 2, box.y + box.height / 2);
  await page.mouse.down();
  await page.mouse.move(box.x + box.width / 2, box.y + box.height / 2 + ((await column(page, '2026-11-14').boundingBox())?.height ?? 1200) / 24, { steps: 8 });
  await expect(block.getByTestId('resize-live')).toHaveText('until 11:00');
  await page.mouse.up();
  await expect(blockOf(page, name)).toHaveAccessibleName(new RegExp(`^${name}, 09:00 to 11:00`));
  await expect.poll(() => serverTimes(request, id)).toEqual({ start: '2026-11-14T09:00', end: '2026-11-14T11:00' });
  const again = await reopened(browser);
  await expect(blockOf(again.page, name)).toHaveAccessibleName(new RegExp(`^${name}, 09:00 to 11:00`));
  // Clicking a block without moving still opens it.
  await blockOf(again.page, name).getByRole('button', { name }).click();
  await expect(again.page.getByRole('textbox', { name: 'Title' })).toHaveValue(name);
  await again.close();
});

test('the resize handle takes ArrowDown and ArrowUp in 15-minute steps and says how to move the event', async ({ page, request }) => {
  const { name, id } = await makeEvent(request);
  await openWeek(page, 'light', 'collapsed');
  const handle = blockOf(page, name).getByTestId('resize-handle');
  await expect(handle).toHaveAccessibleName('Change when this event ends, now 10:00, 60 minutes long');
  await expect(handle).toHaveAccessibleDescription(/Alt and the arrow keys on the block move the whole event/);
  await handle.focus();
  await expect(handle).toHaveCSS('opacity', '1');
  await page.keyboard.press('ArrowDown');
  await expect(blockOf(page, name)).toHaveAccessibleName(new RegExp(`^${name}, 09:00 to 10:15`));
  await expect.poll(() => serverTimes(request, id)).toEqual({ start: '2026-11-14T09:00', end: '2026-11-14T10:15' });
  await page.keyboard.press('ArrowUp');
  await page.keyboard.press('ArrowUp');
  await expect.poll(() => serverTimes(request, id)).toEqual({ start: '2026-11-14T09:00', end: '2026-11-14T09:45' });
});

test('an open event follows the block when it is dragged, and the panel does not write the old times back', async ({ page, request }) => {
  const { name, id } = await makeEvent(request);
  await openWeek(page, 'light', 'collapsed');
  await blockOf(page, name).getByRole('button', { name }).click();
  // The card shows the time as a line; pressing it opens the From and To fields in place.
  await page.getByTestId('card-when').click();
  await expect(page.getByLabel('From', { exact: true })).toHaveValue('09:00');
  await carry(page, blockOf(page, name), '2026-11-12', 11 * 60);
  await page.mouse.up();
  await expect(page.getByLabel('From', { exact: true })).toHaveValue('11:00');
  await expect(page.getByLabel('To', { exact: true })).toHaveValue('12:00');
  await expect(page.getByRole('button', { name: /^Day.*Thu 12 Nov/ })).toBeVisible();
  await page.getByRole('textbox', { name: 'Title' }).fill(`${name} again`);
  await page.getByRole('textbox', { name: 'Title' }).press('Enter');
  await expect.poll(() => serverTimes(request, id)).toEqual({ start: '2026-11-12T11:00', end: '2026-11-12T12:00' });
});

test('an occurrence of a repeating event asks where the change goes; "Only this event" moves that occurrence alone', async ({ page, request }) => {
  const { name, id } = await makeEvent(request, { rrule: 'FREQ=WEEKLY;BYDAY=SA' });
  await openWeek(page, 'light', 'collapsed');
  await carry(page, blockOf(page, name), '2026-11-10', 14 * 60);
  await page.mouse.up();
  const popover = page.getByRole('dialog', { name: 'Apply the change to' });
  await expect(popover).toBeVisible();
  await expect(popover.getByRole('button')).toHaveText(['Only this event', 'This and following', 'All events', 'Cancel']);
  // The block waits at its proposal, and nothing is written yet.
  await expect(column(page, '2026-11-10').getByRole('group', { name: new RegExp(`^${name}, 14:00 to 15:00`) })).toBeVisible();
  expect(await serverTimes(request, id)).toEqual({ start: '2026-11-14T09:00', end: '2026-11-14T10:00' });
  await popover.getByRole('button', { name: 'Only this event' }).click();
  await expect(popover).toHaveCount(0);
  await expect(column(page, '2026-11-10').getByRole('group', { name: new RegExp(`^${name}, 14:00 to 15:00`) })).toBeVisible();
  await expect
    .poll(async () => {
      const headers = { Authorization: await adminToken(request) };
      const week: { instances: Array<{ object: string; start: string }> } = await (await request.get(WEEK, { headers })).json();
      return week.instances.filter((instance) => instance.object === id).map((instance) => instance.start.slice(0, 16));
    })
    .toEqual(['2026-11-10T14:00', '2026-11-21T09:00', '2026-11-28T09:00']);
});

test('Cancel puts the block back, and writes nothing', async ({ page, request }) => {
  const { name, id } = await makeEvent(request, { rrule: 'FREQ=WEEKLY;BYDAY=SA' });
  await openWeek(page, 'light', 'collapsed');
  await carry(page, blockOf(page, name), '2026-11-10', 14 * 60);
  await page.mouse.up();
  await page.getByRole('dialog', { name: 'Apply the change to' }).getByRole('button', { name: 'Cancel' }).click();
  await expect(column(page, '2026-11-14').getByRole('group', { name: new RegExp(`^${name}, 09:00 to 10:00`) })).toBeVisible();
  await expect(column(page, '2026-11-10').getByRole('group', { name: new RegExp(`^${name}, `) })).toHaveCount(0);
  expect(await serverTimes(request, id)).toEqual({ start: '2026-11-14T09:00', end: '2026-11-14T10:00' });
});

test('resizing an occurrence of a repeating event asks too, and "All events" changes the series', async ({ page, request }) => {
  const { name, id } = await makeEvent(request, { rrule: 'FREQ=WEEKLY;BYDAY=SA' });
  await openWeek(page, 'light', 'collapsed');
  const handle = blockOf(page, name).getByTestId('resize-handle');
  await handle.focus();
  await page.keyboard.press('ArrowDown');
  const popover = page.getByRole('dialog', { name: 'Apply the change to' });
  await expect(popover).toBeVisible();
  await popover.getByRole('button', { name: 'All events' }).click();
  await expect.poll(() => serverTimes(request, id)).toEqual({ start: '2026-11-14T09:00', end: '2026-11-14T10:15' });
  // Focus is back on the edge, so the keyboard carries on.
  await expect(blockOf(page, name).getByTestId('resize-handle')).toBeFocused();
});

test('dinners are no event blocks, birthdays and read-only blocks cannot be dragged, and have no bottom edge', async ({ page, request }) => {
  await openWeek(page, 'light', 'collapsed');
  // A planned dinner can be dragged (onto another day's dinner or the rail's Calendar), but it is no event block: nothing in the row moves in the grid.
  await expect(page.getByRole('group', { name: 'Dinner' }).getByTestId('event-block')).toHaveCount(0);
  // Birthdays and holidays in the all-day row are quiet chips that do not move (the events of the row do: event-move-more.spec.ts).
  await expect(page.getByRole('group', { name: 'All day', exact: true }).locator('[draggable="true"]').filter({ hasText: /birthday|holiday/i })).toHaveCount(0);
  const headers = { Authorization: await adminToken(request) };
  const week: { instances: Array<{ summary: string; readOnly: boolean; allDay: boolean }> } = await (await request.get(WEEK, { headers })).json();
  const readOnly = week.instances.filter((instance) => instance.readOnly && !instance.allDay);
  for (const instance of readOnly) {
    const block = page.getByRole('group', { name: new RegExp(`^${instance.summary}, `) }).first();
    if (await block.count()) {
      await expect(block).toHaveAttribute('draggable', 'false');
      await expect(block.getByTestId('resize-handle')).toHaveCount(0);
    }
  }
  // The seeded week's own blocks that the household may write are draggable.
  await expect(page.getByRole('group', { name: /^Deep work, / })).toHaveAttribute('draggable', 'true');
});

test('dragging on an empty column still makes a new event, and a plain click on it deselects', async ({ page }) => {
  await openWeek(page, 'light', 'collapsed');
  await page.getByRole('group', { name: /^Deep work, / }).getByRole('button', { name: 'Deep work' }).click();
  await expect(page.getByRole('textbox', { name: 'Title' })).toHaveValue('Deep work');
  const spot = await pointAt(page, '2026-11-15', 10 * 60 + 15);
  await page.mouse.click(spot.x, spot.y);
  await expect(page.getByRole('textbox', { name: 'Title' })).toHaveCount(0);
  const title = unique('Fresh');
  await dragNewEvent(page, '2026-11-15', 19, 20, title);
  await expect(page.getByRole('group', { name: new RegExp(`^${title}, 19:00 to 20:00`) })).toBeVisible();
  const headers = { Authorization: await adminToken(page.request) };
  const week: { instances: Array<{ summary: string; object: string }> } = await (await page.request.get(WEEK, { headers })).json();
  const object = week.instances.find((instance) => instance.summary === title)?.object;
  if (object) made.push(object);
});
