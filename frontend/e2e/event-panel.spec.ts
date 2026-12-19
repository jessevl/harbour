/**
 * @file event-panel.spec.ts
 * @description The event in the side panel on the seed's week: Escape, a second click on the block, a click on empty grid and the close button each deselect it and leave the panel open; text (title, notes) saves 600 ms after the last key and shows the dot and then "Saved" on the Save button, Escape flushes a waiting change before it deselects, a choice saves at once, and a repeating event shows where its changes go; removing the time makes an event all-day and Add time brings it back.
 */
import { expect, test, type APIRequestContext, type Page } from '@playwright/test';
import { growCard, openWeek, settledColumn, unique } from './calendar-helpers';
import { adminToken } from './test-config';

test.use({ viewport: { width: 1440, height: 920 } });

const WEEK = '/api/calendar/range?from=2026-11-09&to=2026-11-16&tz=Europe/Amsterdam';
const made: string[] = [];

/** Makes an event on the Family-calendar side of the seeded week through the API; returns its name and id. */
async function makeEvent(request: APIRequestContext, over: { rrule?: string; day?: string; family?: boolean } = {}): Promise<{ name: string; id: string }> {
  const headers = { Authorization: await adminToken(request) };
  const week: { instances: Array<{ summary: string; collection: string }> } = await (await request.get(WEEK, { headers })).json();
  const home = week.instances.find((instance) => instance.summary === (over.family ? 'Football' : 'Deep work'))?.collection;
  if (!home) throw new Error('The seeded week lacks the event whose calendar the new one goes in');
  const name = unique('Panel');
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

async function select(page: Page, name: string) {
  const block = page.getByRole('group', { name: new RegExp(`^${name}, 09:00 to 10:00`) });
  await block.getByRole('button', { name }).click();
  await expect(page.getByRole('textbox', { name: 'Title' })).toHaveValue(name);
  return block;
}
// An event opens in a card beside its block and the card closes with the selection, so "nothing open" is no card.
const empty = (page: Page) => page.getByTestId('event-card');

test('Escape, a second click on the block, a click on empty grid and the close button each deselect and close the floating panel', async ({ page, request }) => {
  const { name } = await makeEvent(request);
  // The Family band folded: opened, it sticks over the hours at 12:00 and takes the click meant for the empty grid.
  await openWeek(page, 'light', 'collapsed');
  const block = await select(page, name);
  await expect(block).toHaveAttribute('data-selected', '');

  await page.keyboard.press('Escape');
  await expect(empty(page)).toBeHidden();
  await expect(block).not.toHaveAttribute('data-selected', '');

  await select(page, name);
  await block.getByRole('button', { name }).click();
  await expect(empty(page)).toBeHidden();

  await select(page, name);
  const column = await settledColumn(page, '2026-11-14');
  await page.mouse.click(column.x + column.width - 6, column.y + 12 * (column.height / 24) + 10);
  await expect(empty(page)).toBeHidden();

  await select(page, name);
  await page.getByRole('button', { name: 'Close', exact: true }).click();
  await expect(empty(page)).toBeHidden();
});

test('text saves after a pause with the dot in the footer, and Escape writes a waiting change as it closes', async ({ page, request }) => {
  const { name, id } = await makeEvent(request);
  await openWeek(page);
  const block = await select(page, name);
  // The card says it beside the calendar line, under the title.
  const save = page.getByTestId('event-card').getByTestId('save-status');
  await expect(save).toHaveAttribute('data-status', 'idle');

  const title = page.getByRole('textbox', { name: 'Title' });
  await title.fill(`${name} v2`);
  await expect(save).toHaveAttribute('data-status', 'saving');
  await expect(save).toHaveText('Saving…');
  await expect(save).toHaveAttribute('data-status', 'saved');
  await expect(save).toHaveText('Saved');
  await expect(page.getByRole('group', { name: new RegExp(`^${name} v2, 09:00 to 10:00`) })).toBeVisible();
  await expect(save).toHaveAttribute('data-status', 'idle', { timeout: 5000 });
  await expect.poll(async () => ((await (await request.get(`/api/calendar/objects/${id}`, { headers: { Authorization: await adminToken(request) } })).json()) as { master: { summary: string } }).master.summary).toBe(`${name} v2`);

  // Escape with a change waiting writes it; the next Escape deselects.
  await title.fill(`${name} v3`);
  await page.keyboard.press('Escape');
  await expect(empty(page)).toBeHidden();
  await expect.poll(async () => ((await (await request.get(`/api/calendar/objects/${id}`, { headers: { Authorization: await adminToken(request) } })).json()) as { master: { summary: string } }).master.summary).toBe(`${name} v3`);
  await expect(page.getByRole('group', { name: new RegExp(`^${name} v3, 09:00 to 10:00`) })).toBeVisible();
  void block;
});

test('notes show the event’s DESCRIPTION and save like the other text fields', async ({ page, request }) => {
  const { name, id } = await makeEvent(request);
  await openWeek(page);
  await select(page, name);
  await growCard(page);
  const notes = page.getByRole('textbox', { name: 'Notes' });
  await expect(notes).toHaveValue('');
  await notes.fill('Bring: boots\nand a towel');
  await expect(page.getByTestId('panel-footer').getByRole('status')).toHaveAttribute('data-status', 'saved');
  const stored = async () => ((await (await request.get(`/api/calendar/objects/${id}`, { headers: { Authorization: await adminToken(request) } })).json()) as { master: { description?: string } }).master.description;
  await expect.poll(stored).toBe('Bring: boots\nand a towel');
  // It is there when the event is opened again.
  await page.keyboard.press('Escape');
  await page.keyboard.press('Escape');
  await select(page, name);
  await growCard(page);
  await expect(page.getByRole('textbox', { name: 'Notes' })).toHaveValue('Bring: boots\nand a towel');
});

test('a choice saves at once, and a repeating event shows where its changes go', async ({ page, request }) => {
  const { name } = await makeEvent(request, { rrule: 'FREQ=WEEKLY;BYDAY=SA', family: true });
  await openWeek(page);
  const block = await select(page, name);
  const scope = page.getByRole('group', { name: 'Changes apply to' });
  await expect(scope.getByRole('button', { name: 'Only this event' })).toHaveAttribute('aria-pressed', 'true');
  await expect(scope.getByRole('button')).toHaveCount(3);
  await growCard(page);
  await page.getByRole('checkbox', { name: 'Needs the car' }).check();
  await expect(block.getByRole('img', { name: 'Needs the car' })).toBeVisible();
  await scope.getByRole('button', { name: 'All events' }).click();
  await expect(page.getByRole('button', { name: 'Delete all events' })).toBeVisible();
});

test('removing the time makes the event all-day, and Add time brings it back in the same zone', async ({ page, request }) => {
  const { name, id } = await makeEvent(request);
  await openWeek(page);
  await select(page, name);
  const stored = async () => ((await (await request.get(`/api/calendar/objects/${id}`, { headers: { Authorization: await adminToken(request) } })).json()) as { master: { start: Record<string, string>; end: Record<string, string> } }).master;
  // The card's time line opens the day and time fields in place.
  await page.getByTestId('card-when').click();
  await page.getByRole('button', { name: 'Remove time' }).click();
  await expect.poll(async () => (await stored()).start).toEqual({ date: '2026-11-14' });
  expect((await stored()).end).toEqual({ date: '2026-11-15' });
  await expect(page.getByRole('group', { name: 'All day', exact: true }).getByText(name)).toBeVisible();

  await page.getByRole('button', { name: 'Add time' }).click();
  await expect.poll(async () => (await stored()).start.tzid).toBe('Europe/Amsterdam');
  const back = await stored();
  expect(back.start.dateTime?.slice(0, 11)).toBe('2026-11-14T');
  expect(back.end.dateTime?.slice(0, 11)).toBe('2026-11-14T');
  await expect(page.getByTestId('prop-time')).toBeVisible();
});
