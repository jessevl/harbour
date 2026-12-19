/**
 * @file event-move-more.spec.ts
 * @description Moving events beyond the hours grid, with a real mouse and real keys on the seed's week: an all-day event dragged across the all-day row and its last day dragged with the edge, an event over midnight carried by its second day and its end dragged, a Month chip dragged to another day (and a repeating one asking where it goes), a Lanes chip dragged to another day, Alt and the arrow keys on a block (the server has the times, the live region says it, focus stays on the block), and the empty Month cell's menu with New event here. Every check reads the saved times from the server.
 */
import { expect, test, type APIRequestContext, type Locator, type Page } from '@playwright/test';
import { chooseView, openWeek, unique } from './calendar-helpers';
import { adminToken } from './test-config';

test.use({ viewport: { width: 1440, height: 920 } });

const RANGE = '/api/calendar/range?from=2026-11-01&to=2026-12-08&tz=Europe/Amsterdam';
const made: string[] = [];
const SHOTS = process.env.CAL_SHOTS;

interface Time {
  date?: string;
  dateTime?: string;
}

/** Makes an event on the Family calendar through the API; `start` and `end` are a date (all-day) or a wall time. */
async function makeEvent(request: APIRequestContext, start: string, end: string, over: { rrule?: string } = {}): Promise<{ name: string; id: string }> {
  const headers = { Authorization: await adminToken(request) };
  const week: { instances: Array<{ summary: string; collection: string }> } = await (await request.get(RANGE, { headers })).json();
  const home = week.instances.find((instance) => instance.summary === 'Deep work')?.collection;
  if (!home) throw new Error('Deep work is not in the seeded range');
  const name = unique('Move');
  const time = (value: string) => (value.length === 10 ? { date: value } : { dateTime: `${value}:00`, tzid: 'Europe/Amsterdam' });
  const response = await request.post('/api/calendar/events', { headers, data: { collection: home, event: { summary: name, start: time(start), end: time(end), ...(over.rrule ? { rrule: over.rrule } : {}) } } });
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

/** The event's start and end as the server holds them, as dates or `YYYY-MM-DDTHH:MM`. */
async function saved(request: APIRequestContext, id: string): Promise<{ start: string; end: string }> {
  const headers = { Authorization: await adminToken(request) };
  const object = (await (await request.get(`/api/calendar/objects/${id}`, { headers })).json()) as { master: { start: Time; end: Time } };
  const text = (time: Time) => time.date ?? (time.dateTime ?? '').slice(0, 16);
  return { start: text(object.master.start), end: text(object.master.end) };
}

/** The (start) of every instance with this title in the range, from the server. */
async function instancesOf(request: APIRequestContext, name: string): Promise<string[]> {
  const headers = { Authorization: await adminToken(request) };
  const range: { instances: Array<{ summary: string; start: string }> } = await (await request.get(RANGE, { headers })).json();
  return range.instances.filter((instance) => instance.summary === name).map((instance) => instance.start.slice(0, 16)).sort();
}

const blockOf = (page: Page, name: string) => page.getByRole('group', { name: new RegExp(`^${name}, `) });
const column = (page: Page, day: string) => page.locator(`div[data-day="${day}"]`);
const allDayCell = (page: Page, day: string) => page.locator(`[data-allday-day="${day}"]`);
const monthCell = (page: Page, day: string) => page.locator(`[role="gridcell"][data-day="${day}"]`);

async function centre(target: Locator): Promise<{ x: number; y: number }> {
  const box = await target.boundingBox();
  if (!box) throw new Error('not on screen');
  return { x: box.x + box.width / 2, y: box.y + box.height / 2 };
}

/** A real drag from the middle of one element to the middle of another. */
async function dragBetween(page: Page, from: Locator, to: Locator, hold?: () => Promise<void>): Promise<void> {
  const a = await centre(from);
  await page.mouse.move(a.x, a.y);
  await page.mouse.down();
  const b = await centre(to);
  await page.mouse.move(b.x, b.y, { steps: 14 });
  await page.mouse.move(b.x + 1, b.y + 1, { steps: 2 });
  if (hold) await hold();
  await page.mouse.up();
}

test('an all-day event is dragged across the all-day row from any of its days, and its last day is dragged with the edge', async ({ page, request }) => {
  // Tuesday 10 and Wednesday 11 (the end is the day after the last day).
  const { name, id } = await makeEvent(request, '2026-11-10', '2026-11-12');
  await openWeek(page);
  await expect(allDayCell(page, '2026-11-10').getByRole('button', { name, exact: true })).toBeVisible();
  // Picked up by its second day's chip and dropped two days later: the whole event moves two days.
  await dragBetween(page, allDayCell(page, '2026-11-11').getByRole('button', { name, exact: true }), allDayCell(page, '2026-11-13'), async () => {
    await expect(allDayCell(page, '2026-11-13')).toHaveCSS('box-shadow', /rgb/);
    if (SHOTS) await page.screenshot({ path: `${SHOTS}/allday-drag.png`, clip: { x: 0, y: 60, width: 1440, height: 260 } });
  });
  await expect.poll(() => saved(request, id)).toEqual({ start: '2026-11-12', end: '2026-11-14' });
  await expect(allDayCell(page, '2026-11-12').getByRole('button', { name, exact: true })).toBeVisible();
  await expect(allDayCell(page, '2026-11-10').getByRole('button', { name, exact: true })).toHaveCount(0);

  // Now Thursday 12 and Friday 13: the edge on Friday's chip is dragged to Sunday 15.
  const last = allDayCell(page, '2026-11-13');
  await last.getByRole('button', { name, exact: true }).hover();
  const edge = last.getByTestId('resize-end-day');
  await expect(edge).toHaveCSS('opacity', '1');
  const from = await centre(edge);
  const to = await centre(allDayCell(page, '2026-11-15'));
  await page.mouse.move(from.x, from.y);
  await page.mouse.down();
  await page.mouse.move(to.x, from.y, { steps: 12 });
  // A dashed outline shows the days it would cover while the edge is held.
  await expect(page.getByTestId('resize-ghost')).toHaveText('until Sun 15 Nov');
  if (SHOTS) await page.screenshot({ path: `${SHOTS}/allday-resize.png`, clip: { x: 0, y: 60, width: 1440, height: 260 } });
  await page.mouse.up();
  await expect.poll(() => saved(request, id)).toEqual({ start: '2026-11-12', end: '2026-11-16' });
});

test('an event that runs over midnight is carried by its second day, keeps its length, and its end is dragged', async ({ page, request }) => {
  const { name, id } = await makeEvent(request, '2026-11-12T22:00', '2026-11-13T06:00');
  await openWeek(page);
  await page.mouse.move(700, 500);
  await page.mouse.wheel(0, -3000);
  const parts = blockOf(page, name);
  await expect(parts).toHaveCount(2);
  const second = column(page, '2026-11-13').getByRole('group', { name: new RegExp(`^${name}, `) });
  const box = await second.boundingBox();
  if (!box) throw new Error('not on screen');
  // Grabbed 2 h below the top of Friday's part, which is 4 h into the event, and carried 1 h down: the event starts an hour later, at 23:00 on Thursday. An hour is as tall as the grid has fitted it to the window.
  const hour = ((await column(page, '2026-11-13').boundingBox())?.height ?? 24 * 50) / 24;
  await page.mouse.move(box.x + box.width / 2, box.y + 2 * hour);
  await page.mouse.down();
  await page.mouse.move(box.x + box.width / 2, box.y + 3 * hour, { steps: 14 });
  await page.mouse.move(box.x + box.width / 2, box.y + 3 * hour + 1, { steps: 2 });
  await expect(page.getByTestId('move-slot')).toHaveCount(2);
  if (SHOTS) await page.screenshot({ path: `${SHOTS}/midnight-drag.png` });
  await page.mouse.up();
  await expect.poll(() => saved(request, id)).toEqual({ start: '2026-11-12T23:00', end: '2026-11-13T07:00' });
  await expect(blockOf(page, name)).toHaveCount(2);

  // The end edge is on Friday's part: dragged down an hour it ends at 08:00.
  const part = column(page, '2026-11-13').getByRole('group', { name: new RegExp(`^${name}, `) });
  await part.hover();
  const handle = part.getByTestId('resize-handle');
  const h = await centre(handle);
  await page.mouse.move(h.x, h.y);
  await page.mouse.down();
  await page.mouse.move(h.x, h.y + hour, { steps: 8 });
  await page.mouse.up();
  await expect.poll(() => saved(request, id)).toEqual({ start: '2026-11-12T23:00', end: '2026-11-13T08:00' });
});

test('a Month chip is dragged to another day and keeps its time; a repeating event asks where the change goes', async ({ page, request }) => {
  const { name, id } = await makeEvent(request, '2026-11-14T09:00', '2026-11-14T10:00');
  await openWeek(page);
  await chooseView(page, 'Month');
  await dragBetween(page, monthCell(page, '2026-11-14').getByRole('button', { name }), monthCell(page, '2026-11-18'), async () => {
    await expect(monthCell(page, '2026-11-18')).toHaveCSS('box-shadow', /rgb/);
    if (SHOTS) await page.screenshot({ path: `${SHOTS}/month-drag.png` });
  });
  await expect.poll(() => saved(request, id)).toEqual({ start: '2026-11-18T09:00', end: '2026-11-18T10:00' });
  await expect(monthCell(page, '2026-11-18').getByRole('button', { name })).toBeVisible();

  const series = await makeEvent(request, '2026-11-13T09:00', '2026-11-13T10:00', { rrule: 'FREQ=WEEKLY;BYDAY=FR' });
  await page.reload();
  await chooseView(page, 'Month').catch(() => undefined);
  await dragBetween(page, monthCell(page, '2026-11-20').getByRole('button', { name: series.name }), monthCell(page, '2026-11-24'));
  const popover = page.getByTestId('scope-popover');
  await expect(popover).toBeVisible();
  await popover.getByRole('button', { name: 'Only this event' }).click();
  await expect.poll(() => instancesOf(request, series.name)).toEqual(expect.arrayContaining(['2026-11-13T09:00', '2026-11-24T09:00', '2026-11-27T09:00']));
  expect(await instancesOf(request, series.name)).not.toContain('2026-11-20T09:00');
});

test('a Lanes chip is dragged to another day and keeps its time', async ({ page, request }) => {
  const { name, id } = await makeEvent(request, '2026-11-14T09:00', '2026-11-14T10:00');
  await openWeek(page);
  await chooseView(page, 'Lanes');
  await expect(page.getByRole('table', { name: 'Lanes' })).toBeVisible();
  // Saturday is the sixth day of the row it is in; it goes to Tuesday of the same row.
  const row = page.getByRole('row').filter({ has: page.getByRole('button', { name }) });
  await dragBetween(page, row.getByRole('cell').nth(5).getByRole('button', { name }), row.getByRole('cell').nth(1));
  await expect.poll(() => saved(request, id)).toEqual({ start: '2026-11-10T09:00', end: '2026-11-10T10:00' });
  await expect(row.getByRole('cell').nth(1).getByRole('button', { name })).toBeVisible();
});

test('Alt and the arrow keys move a focused block, announce it, and keep focus on it', async ({ page, request }) => {
  const { name, id } = await makeEvent(request, '2026-11-14T09:00', '2026-11-14T10:00');
  await openWeek(page);
  const title = blockOf(page, name).getByRole('button', { name });
  await title.focus();
  await expect(blockOf(page, name)).toHaveAccessibleDescription(/Alt and the arrow keys move it/);
  await page.keyboard.press('Alt+ArrowDown');
  await page.keyboard.press('Alt+ArrowDown');
  await expect.poll(() => saved(request, id)).toEqual({ start: '2026-11-14T09:30', end: '2026-11-14T10:30' });
  await expect(page.locator('#calendar-live')).toHaveText(`${name}: Sat 14 Nov, 09:30 to 10:30`);
  await expect(blockOf(page, name).getByRole('button', { name })).toBeFocused();
  await page.keyboard.press('Alt+Shift+ArrowDown');
  await expect.poll(() => saved(request, id)).toEqual({ start: '2026-11-14T09:30', end: '2026-11-14T10:45' });
  // To the next day: the block is drawn in another column and keeps the focus.
  await page.keyboard.press('Alt+ArrowRight');
  await expect.poll(() => saved(request, id)).toEqual({ start: '2026-11-15T09:30', end: '2026-11-15T10:45' });
  await expect(column(page, '2026-11-15').getByRole('group', { name: new RegExp(`^${name}, `) }).getByRole('button', { name })).toBeFocused();
  if (SHOTS) await page.screenshot({ path: `${SHOTS}/keys.png` });
});

test('four quick Alt+Down presses are one saved change of an hour, with no conflict notice', async ({ page, request }) => {
  const { name, id } = await makeEvent(request, '2026-11-14T09:00', '2026-11-14T10:00');
  await openWeek(page);
  const headers = { Authorization: await adminToken(request) };
  const etagOf = async () => ((await (await request.get(`/api/calendar/objects/${id}`, { headers })).json()) as { etag: string }).etag;
  const before = await etagOf();
  await blockOf(page, name).getByRole('button', { name }).focus();
  for (let i = 0; i < 4; i += 1) await page.keyboard.press('Alt+ArrowDown');
  // Shown at once, before anything is written.
  await expect(blockOf(page, name)).toHaveAccessibleName(new RegExp(`^${name}, 10:00 to 11:00`));
  await expect.poll(() => saved(request, id)).toEqual({ start: '2026-11-14T10:00', end: '2026-11-14T11:00' });
  // One write: the ETag moved once (a create is version 1, one patch makes the next).
  const after = await etagOf();
  expect(after).not.toBe(before);
  await page.waitForTimeout(1500);
  expect(await etagOf()).toBe(after);
  await expect(page.getByText(/Someone changed the same thing/)).toHaveCount(0);
  // Escape before the write puts the block back.
  await blockOf(page, name).getByRole('button', { name }).focus();
  await page.keyboard.press('Alt+ArrowDown');
  await page.keyboard.press('Escape');
  await page.waitForTimeout(1000);
  await expect(blockOf(page, name)).toHaveAccessibleName(new RegExp(`^${name}, 10:00 to 11:00`));
  expect(await saved(request, id)).toEqual({ start: '2026-11-14T10:00', end: '2026-11-14T11:00' });
});

test('an empty cell of the Month has a menu with New event here, which opens the new-event popover for that day', async ({ page, request }) => {
  await openWeek(page);
  await chooseView(page, 'Month');
  const cell = monthCell(page, '2026-11-19');
  const box = await cell.boundingBox();
  if (!box) throw new Error('not on screen');
  await page.mouse.click(box.x + box.width / 2, box.y + box.height - 12, { button: 'right' });
  const menu = page.getByRole('menu');
  await expect(menu.getByRole('menuitem')).toHaveText(['New event here']);
  if (SHOTS) await page.screenshot({ path: `${SHOTS}/month-menu.png` });
  await menu.getByRole('menuitem', { name: 'New event here' }).click();
  const popover = page.getByRole('dialog', { name: 'New event' });
  await expect(popover).toBeVisible();
  const name = unique('Menu');
  await popover.getByRole('textbox', { name: 'Title' }).fill(name);
  await popover.getByRole('textbox', { name: 'Title' }).press('Enter');
  await expect(popover).toHaveCount(0);
  await expect.poll(async () => instancesOf(request, name)).toEqual(['2026-11-19T00:00']);
  const headers = { Authorization: await adminToken(request) };
  const range: { instances: Array<{ summary: string; object: string }> } = await (await request.get(RANGE, { headers })).json();
  const object = range.instances.find((instance) => instance.summary === name)?.object;
  if (object) made.push(object);
});
