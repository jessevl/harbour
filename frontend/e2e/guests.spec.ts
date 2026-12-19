/**
 * @file guests.spec.ts
 * @description Guests in the event panel: Jelle opens an event, adds koos@example.org in the Guests field and sees "No answer yet" next to him; after Koos's answer is written to the event (the server does this when his reply arrives by mail; here the API does) the panel shows "Accepted". The event is made through the API on the seeded week and put back.
 */
import { expect, test } from '@playwright/test';
import { openWeek, unique } from './calendar-helpers';
import { adminToken } from './test-config';

test.use({ viewport: { width: 1440, height: 920 } });

const WEEK = '/api/calendar/range?from=2026-11-09&to=2026-11-16&tz=Europe/Amsterdam';

test('a guest is added in the panel and the answer shows', async ({ page, request }) => {
  const headers = { Authorization: await adminToken(request) };
  const week: { instances: Array<{ summary: string; collection: string }> } = await (await request.get(WEEK, { headers })).json();
  const home = week.instances.find((instance) => instance.summary === 'Deep work')?.collection;
  if (!home) throw new Error('Deep work is not in the seeded week');
  const name = unique('Dinner');
  const made = await request.post('/api/calendar/events', {
    headers,
    data: { collection: home, event: { summary: name, start: { dateTime: '2026-11-14T18:00:00', tzid: 'Europe/Amsterdam' }, end: { dateTime: '2026-11-14T19:00:00', tzid: 'Europe/Amsterdam' } } },
  });
  expect(made.status()).toBe(201);
  const id = ((await made.json()) as { object: { id: string } }).object.id;
  try {
    await openWeek(page);
    await page.getByRole('group', { name: new RegExp(`^${name}, 18:00 to 19:00`) }).getByRole('button', { name }).click();
    // The summary card has one Guests row; pressing "Add guests" opens the field in place.
    await page.getByTestId('event-card').getByRole('button', { name: 'Add guests' }).click();
    const guests = page.getByTestId('guests');
    const field = guests.getByRole('combobox');
    await field.fill('koos@example.org');
    await field.press('Enter');
    await expect(guests.getByRole('list', { name: 'Guest answers' })).toContainText('koos@example.org');
    await expect(guests.getByRole('list', { name: 'Guest answers' })).toContainText('No answer yet');

    // The answer arrives by mail; the server writes it to the event.
    await expect
      .poll(async () => {
        const object = await request.get(`/api/calendar/objects/${id}`, { headers });
        return ((await object.json()) as { master: { attendees?: unknown[] } }).master.attendees?.length ?? 0;
      })
      .toBe(1);
    const current = (await (await request.get(`/api/calendar/objects/${id}`, { headers })).json()) as { master: { attendees: Array<{ email: string }> } };
    const answered = await request.patch(`/api/calendar/events/${id}`, { headers, data: { scope: 'series', changes: { attendees: { from: current.master.attendees, to: [{ email: 'koos@example.org', partstat: 'accepted' }] } } } });
    expect(answered.ok()).toBeTruthy();
    const stored = (await (await request.get(`/api/calendar/objects/${id}`, { headers })).json()) as { master: { attendees: Array<{ partstat?: string }> } };
    expect(stored.master.attendees[0]?.partstat).toBe('accepted');
    await page.reload();
    await page.getByRole('group', { name: new RegExp(`^${name}, 18:00 to 19:00`) }).getByRole('button', { name }).click();
    // The card's Guests row lists each guest with their answer.
    await expect(page.getByTestId('card-guests').getByRole('list', { name: 'Guest answers' })).toContainText('Accepted');
  } finally {
    const object = await request.get(`/api/calendar/objects/${id}`, { headers });
    if (object.ok()) await request.delete(`/api/calendar/events/${id}?notify=0`, { headers: { ...headers, 'If-Match': ((await object.json()) as { etag: string }).etag } });
  }
});
