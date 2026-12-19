/**
 * @file compose-cancel.spec.ts
 * @description Deleting an event with guests: the event panel asks "Tell the 1 person?" first; "Tell them and delete" deletes the event with a plain DELETE (the server sends the cancellation by mail), "Delete without telling" asks for `notify=0`; "Keep the event" leaves it alone. The event is made through the API on the Family side of the seed's week and put back.
 */
import { expect, test, type APIRequestContext } from '@playwright/test';
import { openWeek, unique } from './calendar-helpers';
import { adminToken } from './test-config';

test.use({ viewport: { width: 1440, height: 920 } });

const WEEK = '/api/calendar/range?from=2026-11-09&to=2026-11-16&tz=Europe/Amsterdam';
const made: string[] = [];

async function makeEventWithGuest(request: APIRequestContext): Promise<{ name: string; id: string }> {
  const headers = { Authorization: await adminToken(request) };
  const week: { instances: Array<{ summary: string; collection: string }> } = await (await request.get(WEEK, { headers })).json();
  const home = week.instances.find((instance) => instance.summary === 'Deep work')?.collection;
  if (!home) throw new Error('Deep work is not in the seeded week');
  const name = unique('Guests');
  const response = await request.post('/api/calendar/events', {
    headers,
    data: { collection: home, event: { summary: name, start: { dateTime: '2026-11-14T09:00:00', tzid: 'Europe/Amsterdam' }, end: { dateTime: '2026-11-14T10:00:00', tzid: 'Europe/Amsterdam' }, attendees: [{ email: 'wil@example.org', name: 'Wil' }] } },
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

test('an event with a guest asks before it is deleted and sends the cancellation', async ({ page, request }) => {
  const { name, id } = await makeEventWithGuest(request);
  const deletes: string[] = [];
  page.on('request', (r) => {
    if (r.method() === 'DELETE' && r.url().includes(`/api/calendar/events/${id}`)) deletes.push(r.url());
  });
  await openWeek(page);
  await page.getByRole('group', { name: new RegExp(`^${name}, 09:00 to 10:00`) }).getByRole('button', { name }).click();
  await expect(page.getByRole('textbox', { name: 'Title' })).toHaveValue(name);

  await page.getByRole('button', { name: 'Delete event' }).click();
  const ask = page.getByTestId('tell-guests');
  await expect(ask).toContainText('Tell the 1 person');
  await ask.getByRole('button', { name: 'Keep the event' }).click();
  await expect(ask).toHaveCount(0);
  await expect(page.getByRole('textbox', { name: 'Title' })).toHaveValue(name);

  await page.getByRole('button', { name: 'Delete event' }).click();
  await page.getByTestId('tell-guests').getByRole('button', { name: 'Tell them and delete' }).click();
  await expect.poll(() => deletes.length).toBe(1);
  expect(deletes[0]).not.toContain('notify=0');
  await expect(page.getByRole('group', { name: new RegExp(`^${name}`) })).toHaveCount(0);
});
