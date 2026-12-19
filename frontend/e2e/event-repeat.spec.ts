/**
 * @file event-repeat.spec.ts
 * @description Editing a repeat in the event panel and the place on a map: every 2 weeks for all events writes the new rule to the series; "This and following" on the second Saturday ends the first series with UNTIL and starts a new one with the new rule and its own UID; the place opens OpenStreetMap as a plain link.
 */
import { expect, test, type APIRequestContext, type Page } from '@playwright/test';
import { growCard, openWeek, unique } from './calendar-helpers';
import { adminToken } from './test-config';

test.use({ viewport: { width: 1440, height: 920 } });

const WEEK = '/api/calendar/range?from=2026-11-09&to=2026-11-16&tz=Europe/Amsterdam';
const made: string[] = [];

interface Stored {
  id: string;
  master: { rrule?: string; uid: string; location?: string };
}

/** Makes a weekly Saturday series that began on 7 November, so the one on the 14th is its second event. */
async function makeSeries(request: APIRequestContext): Promise<{ name: string; id: string }> {
  const headers = { Authorization: await adminToken(request) };
  const week: { instances: Array<{ summary: string; collection: string }> } = await (await request.get(WEEK, { headers })).json();
  const home = week.instances.find((instance) => instance.summary === 'Deep work')?.collection;
  if (!home) throw new Error('Deep work is not in the seeded week');
  const name = unique('Repeat');
  const response = await request.post('/api/calendar/events', {
    headers,
    data: { collection: home, event: { summary: name, start: { dateTime: '2026-11-07T09:00:00', tzid: 'Europe/Amsterdam' }, end: { dateTime: '2026-11-07T10:00:00', tzid: 'Europe/Amsterdam' }, rrule: 'FREQ=WEEKLY;BYDAY=SA' } },
  });
  expect(response.status()).toBe(201);
  const id = ((await response.json()) as { object: { id: string } }).object.id;
  made.push(id);
  return { name, id };
}

const stored = async (request: APIRequestContext, id: string) => (await (await request.get(`/api/calendar/objects/${id}`, { headers: { Authorization: await adminToken(request) } })).json()) as Stored;

test.afterEach(async ({ request }) => {
  const headers = { Authorization: await adminToken(request) };
  const week: { instances: Array<{ summary: string; object: string }> } = await (await request.get(WEEK, { headers })).json();
  const names = new Set<string>();
  for (const id of made.splice(0)) {
    const object = await request.get(`/api/calendar/objects/${id}`, { headers });
    if (object.ok()) names.add(((await object.json()) as { master: { summary: string } }).master.summary);
  }
  const doomed = new Set(week.instances.filter((i) => names.has(i.summary)).map((i) => i.object));
  for (const id of doomed) {
    const object = await request.get(`/api/calendar/objects/${id}`, { headers });
    if (object.ok()) await request.delete(`/api/calendar/events/${id}`, { headers: { ...headers, 'If-Match': ((await object.json()) as { etag: string }).etag } });
  }
});

async function select(page: Page, name: string) {
  const block = page.getByRole('group', { name: new RegExp(`^${name}, 09:00 to 10:00`) });
  await block.getByRole('button', { name }).click();
  await expect(page.getByRole('textbox', { name: 'Title' })).toHaveValue(name);
}

test('every 2 weeks for all events writes the rule to the series', async ({ page, request }) => {
  const { name, id } = await makeSeries(request);
  await openWeek(page);
  await select(page, name);
  await page.getByRole('group', { name: 'Changes apply to' }).getByRole('button', { name: 'All events' }).click();
  // The repeat rows are in the full sheet: "More options" on the card grows it, with the rest open.
  await growCard(page);
  await page.getByLabel('Repeat every').fill('2');
  await expect.poll(async () => (await stored(request, id)).master.rrule).toBe('FREQ=WEEKLY;INTERVAL=2;BYDAY=SA');
});

test('this and following splits the series: the old one ends with UNTIL, the new one starts with its own UID', async ({ page, request }) => {
  const { name, id } = await makeSeries(request);
  const before = (await stored(request, id)).master.uid;
  await openWeek(page);
  await select(page, name);
  await page.getByRole('group', { name: 'Changes apply to' }).getByRole('button', { name: 'This and following' }).click();
  await growCard(page);
  await page.getByLabel('Repeat every').fill('2');
  await expect.poll(async () => (await stored(request, id)).master.rrule).toMatch(/UNTIL=/);
  expect((await stored(request, id)).master.uid).toBe(before);
  const headers = { Authorization: await adminToken(request) };
  const week: { instances: Array<{ summary: string; object: string }> } = await (await request.get(WEEK, { headers })).json();
  const next = week.instances.find((i) => i.summary === name);
  expect(next).toBeDefined();
  expect(next?.object).not.toBe(id);
  const created = await stored(request, next?.object ?? '');
  made.push(created.id);
  expect(created.master.rrule).toBe('FREQ=WEEKLY;INTERVAL=2;BYDAY=SA');
  expect(created.master.uid).not.toBe(before);
});

test('the place opens in OpenStreetMap as a plain link', async ({ page, request }) => {
  const { name } = await makeSeries(request);
  await openWeek(page);
  await select(page, name);
  await growCard(page);
  await page.getByRole('textbox', { name: 'Place' }).fill('Sportpark Zuid, Amsterdam');
  const link = page.getByTestId('place-link');
  await expect(link).toHaveAttribute('href', 'https://www.openstreetmap.org/search?query=Sportpark%20Zuid%2C%20Amsterdam');
  await expect(link).toHaveAttribute('target', '_blank');
});
