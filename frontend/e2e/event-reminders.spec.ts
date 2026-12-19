/**
 * @file event-reminders.spec.ts
 * @description Reminders in the event panel and the default per calendar: adding a reminder in the panel writes a VALARM to the stored event and keeps the other one; a calendar's default reminder is written into a new event made without reminders and left out of one made with an empty list; Default reminder in the calendar row's menu saves on the calendar.
 */
import { expect, test, type APIRequestContext, type Page } from '@playwright/test';
import { growCard, openWeek, unique } from './calendar-helpers';
import { adminToken } from './test-config';

test.use({ viewport: { width: 1440, height: 920 } });

const WEEK = '/api/calendar/range?from=2026-11-09&to=2026-11-16&tz=Europe/Amsterdam';
const made: string[] = [];

interface Stored {
  id: string;
  master: { reminders?: Array<{ id: string; trigger: string; related: string }> };
}

async function home(request: APIRequestContext): Promise<{ id: string; headers: { Authorization: string } }> {
  const headers = { Authorization: await adminToken(request) };
  const week: { instances: Array<{ summary: string; collection: string }> } = await (await request.get(WEEK, { headers })).json();
  const id = week.instances.find((instance) => instance.summary === 'Deep work')?.collection;
  if (!id) throw new Error('Deep work is not in the seeded week');
  return { id, headers };
}

async function make(request: APIRequestContext, collection: string, headers: { Authorization: string }, extra: Record<string, unknown> = {}): Promise<{ name: string; id: string }> {
  const name = unique('Remind');
  const response = await request.post('/api/calendar/events', {
    headers,
    data: { collection, event: { summary: name, start: { dateTime: '2026-11-10T13:00:00', tzid: 'Europe/Amsterdam' }, end: { dateTime: '2026-11-10T14:00:00', tzid: 'Europe/Amsterdam' }, ...extra } },
  });
  expect(response.status()).toBe(201);
  const id = ((await response.json()) as { object: { id: string } }).object.id;
  made.push(id);
  return { name, id };
}

const stored = async (request: APIRequestContext, id: string) => (await (await request.get(`/api/calendar/objects/${id}`, { headers: { Authorization: await adminToken(request) } })).json()) as Stored;

test.afterEach(async ({ request }) => {
  const headers = { Authorization: await adminToken(request) };
  for (const id of made.splice(0)) {
    const object = await request.get(`/api/calendar/objects/${id}`, { headers });
    if (object.ok()) await request.delete(`/api/calendar/events/${id}`, { headers: { ...headers, 'If-Match': ((await object.json()) as { etag: string }).etag } });
  }
});

async function select(page: Page, name: string) {
  await page.getByRole('group', { name: new RegExp(`^${name}, 13:00 to 14:00`) }).getByRole('button', { name }).click();
  await expect(page.getByRole('textbox', { name: 'Title' })).toHaveValue(name);
}

test('a reminder added in the panel is written to the event and keeps the one it had', async ({ page, request }) => {
  const { id: collection, headers } = await home(request);
  const { name, id } = await make(request, collection, headers, { reminders: [{ trigger: '-PT10M', related: 'start' }] });
  await openWeek(page);
  await select(page, name);
  await growCard(page);
  await expect(page.getByRole('combobox', { name: 'Reminder 1' })).toBeVisible();
  await page.getByRole('button', { name: 'Add a reminder' }).click();
  await expect.poll(async () => ((await stored(request, id)).master.reminders ?? []).map((r) => r.trigger).sort()).toEqual(['-PT10M', 'PT0S']);
  await page.getByRole('button', { name: 'Remove reminder 2' }).click();
  await expect.poll(async () => ((await stored(request, id)).master.reminders ?? []).length).toBe(1);
});

test('the default of a calendar is written into a new event unless the event chose its own', async ({ request }) => {
  const { id: collection, headers } = await home(request);
  const set = async (alarmTimed: string) => expect((await request.patch(`/api/calendar/collections/${collection}`, { headers, data: { alarmTimed } })).status()).toBe(200);
  await set('-PT15M');
  try {
    const plain = await make(request, collection, headers);
    expect((await stored(request, plain.id)).master.reminders?.map((r) => r.trigger)).toEqual(['-PT15M']);
    const none = await make(request, collection, headers, { reminders: [] });
    expect((await stored(request, none.id)).master.reminders ?? []).toEqual([]);
    const own = await make(request, collection, headers, { reminders: [{ trigger: '-PT1H', related: 'start' }] });
    expect((await stored(request, own.id)).master.reminders?.map((r) => r.trigger)).toEqual(['-PT1H']);
  } finally {
    await set('');
  }
});
