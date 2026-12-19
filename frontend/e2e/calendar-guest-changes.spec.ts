/**
 * @file calendar-guest-changes.spec.ts
 * @description The calendar on the real backend at 1440x900: changes to an event with a guest never mail an update by themselves. Several changes made in the open card are asked about once when it closes ("Send the change to Koos?"), Don't send mails nothing, Send mails one "Updated invitation", and a drag asks after the drop. The mails are counted from the outbox (waiting, 10 s undo window) plus the provider's delivered ones.
 */
import { expect, test, type APIRequestContext } from '@playwright/test';
import { openWeek, settledColumn, unique } from './calendar-helpers';
import { adminToken } from './test-config';

test.use({ viewport: { width: 1440, height: 900 } });

const WEEK = '/api/calendar/range?from=2026-11-09&to=2026-11-30&tz=Europe/Amsterdam';
const made: string[] = [];
const GUEST = 'koos@example.org';

async function makeEvent(request: APIRequestContext): Promise<string> {
  const headers = { Authorization: await adminToken(request) };
  const week: { instances: Array<{ summary: string; collection: string }> } = await (await request.get(WEEK, { headers })).json();
  const home = week.instances.find((instance) => instance.summary === 'Deep work')?.collection;
  const name = unique('Guests');
  const response = await request.post('/api/calendar/events', {
    headers,
    data: { collection: home, event: { summary: name, start: { dateTime: '2026-11-14T09:00:00', tzid: 'Europe/Amsterdam' }, end: { dateTime: '2026-11-14T10:00:00', tzid: 'Europe/Amsterdam' }, attendees: [{ email: GUEST, name: 'Koos Bakker' }] } },
  });
  expect(response.status()).toBe(201);
  made.push(((await response.json()) as { object: { id: string } }).object.id);
  return name;
}

/** The mails to the guest about `name`: waiting in the outbox and already delivered. */
async function mails(request: APIRequestContext, name: string): Promise<string[]> {
  const headers = { Authorization: await adminToken(request) };
  const waiting: Array<{ subject: string }> = await (await request.get('/api/mail/outbox', { headers })).json();
  const delivered: Array<{ rcpt: string[]; raw: string }> = await (await request.get('/api/fake/mail/outbox', { headers })).json();
  const subjects = delivered.filter((m) => m.rcpt.includes(GUEST)).map((m) => /^Subject: (.*)$/m.exec(m.raw)?.[1] ?? '');
  return [...waiting.map((m) => m.subject), ...subjects].filter((subject) => subject.includes(name));
}

test.afterEach(async ({ request }) => {
  const headers = { Authorization: await adminToken(request) };
  for (const id of made.splice(0)) {
    const object = await request.get(`/api/calendar/objects/${id}`, { headers });
    if (!object.ok()) continue;
    await request.delete(`/api/calendar/events/${id}?notify=0`, { headers: { ...headers, 'If-Match': ((await object.json()) as { etag: string }).etag } });
  }
});

test('three changes in the card are one question when it closes, and Don\'t send mails nothing; Send mails one update', async ({ page, request }) => {
  const name = await makeEvent(request);
  await expect.poll(async () => (await mails(request, name)).length).toBe(1);
  await openWeek(page, 'light', 'collapsed');
  const block = page.getByRole('group', { name: new RegExp(`^${name}, `) });
  await block.getByRole('button', { name }).click();
  const card = page.getByTestId('event-card');
  await expect(card).toBeVisible();
  // The card is a summary: the guest is a chip with the answer.
  await expect(card.getByRole('list', { name: 'Guest answers' })).toContainText('Koos Bakker');
  await card.getByRole('button', { name: 'Add a place' }).click();
  await card.getByRole('textbox', { name: 'Place' }).fill('Cafe Noord');
  await page.keyboard.press('Enter');
  await card.getByTestId('card-when').click();
  await card.getByLabel('From', { exact: true }).fill('10:00');
  await card.getByLabel('From', { exact: true }).press('Enter');
  await card.getByRole('textbox', { name: 'Title' }).fill(`${name} moved`);
  await card.getByRole('textbox', { name: 'Title' }).press('Enter');
  // Nothing is asked while the card is open, and nothing is mailed.
  await expect(page.getByTestId('send-change')).toHaveCount(0);
  await page.keyboard.press('Escape');
  const ask = page.getByTestId('send-change');
  await expect(ask).toContainText('Send the change to Koos?');
  await page.waitForTimeout(1500);
  expect(await mails(request, name)).toHaveLength(1);
  await ask.getByRole('button', { name: "Don't send" }).click();
  await expect(ask).toHaveCount(0);
  await page.waitForTimeout(1500);
  expect(await mails(request, name)).toHaveLength(1);

  // Another change, this time sent: one "Updated invitation".
  await page.getByRole('group', { name: new RegExp(`^${name} moved, `) }).getByRole('button', { name: `${name} moved` }).click();
  await page.getByTestId('event-card').getByRole('button', { name: /^Place: / }).click();
  await page.getByTestId('event-card').getByRole('textbox', { name: 'Place' }).fill('Cafe Zuid');
  await page.keyboard.press('Enter');
  await page.keyboard.press('Escape');
  await page.getByTestId('send-change').getByRole('button', { name: 'Send', exact: true }).click();
  await expect.poll(async () => (await mails(request, name)).length).toBe(2);
  expect((await mails(request, name)).some((subject) => subject.startsWith('Updated invitation'))).toBe(true);
});

test('a drag of an event with a guest asks after the drop and mails nothing until Send', async ({ page, request }) => {
  const name = await makeEvent(request);
  await expect.poll(async () => (await mails(request, name)).length).toBe(1);
  await openWeek(page, 'light', 'collapsed');
  const from = await page.getByRole('group', { name: new RegExp(`^${name}, `) }).boundingBox();
  const target = await settledColumn(page, '2026-11-10');
  if (!from) throw new Error('the block is not on screen');
  const grab = from.height / 2;
  await page.mouse.move(from.x + from.width / 2, from.y + grab);
  await page.mouse.down();
  const y = target.y + (14 * target.height) / 24;
  await page.mouse.move(target.x + target.width / 2, y + grab, { steps: 12 });
  await page.mouse.move(target.x + target.width / 2, y + grab + 1, { steps: 2 });
  await page.mouse.up();
  const ask = page.getByTestId('send-change');
  await expect(ask).toContainText('Send the change to Koos?');
  await page.waitForTimeout(1500);
  expect(await mails(request, name)).toHaveLength(1);
  await ask.getByRole('button', { name: "Don't send" }).click();
  await page.waitForTimeout(1500);
  expect(await mails(request, name)).toHaveLength(1);
});
