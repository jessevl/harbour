/**
 * @file offline.spec.ts
 * @description The phone flows with no network at 375 px, end to end against the real seeded backend with the service worker running: sign in, let the device warm, take the network away and reload the page (the worker answers the shell, the device the data), then Calendar this week and next, a new event and a change to it, a card edited in People, and a mail opened before read and archived. A write the product says needs a connection (Move to the Home mailbox) says so. With the network back the server holds every write once and in the order made. Everything the spec changes is put back through the API.
 *
 * The dev server delivers modules on demand and its worker keeps what was loaded, so each screen is opened once online (and its sheets and editors with it) before the network goes. The production build precaches the whole shell instead.
 */
import { expect, test, type APIRequestContext, type Page, type Request } from '@playwright/test';
import { unique } from './calendar-helpers';
import { rowOf } from './mail-open';
import { STORAGE_STATE, TEST_USER, openSignedIn, pinClock, tokenFor } from './test-config';

test.describe.configure({ mode: 'serial' });
test.use({ viewport: { width: 375, height: 812 }, hasTouch: true, actionTimeout: 10_000 });

const THREAD = 'Idris turns 8!';

/** True once the device's warm-up for the day has finished (its day is kept in `meta`). */
async function warmed(page: Page): Promise<boolean> {
  return page.evaluate(
    () =>
      new Promise<boolean>((resolve) => {
        const open = indexedDB.open('harbour-offline');
        open.onerror = () => resolve(false);
        open.onsuccess = () => {
          const db = open.result;
          if (!db.objectStoreNames.contains('meta')) {
            db.close();
            resolve(false);
            return;
          }
          const read = db.transaction('meta').objectStore('meta').get('warmedOn');
          read.onsuccess = () => {
            db.close();
            resolve(read.result !== undefined);
          };
          read.onerror = () => {
            db.close();
            resolve(false);
          };
        };
      }),
  );
}

/** The writes the app sends to the server, in the order they were sent, with the status each got. */
interface Sent {
  method: string;
  path: string;
  body: string;
  status: number;
}

const WRITES = /\/api\/(calendar\/events|contacts\/cards|collections\/meals\/records|care\/handoffs\/done|mail\/threads\/[^/]+\/(archive|unarchive))/;

function watchWrites(page: Page): Sent[] {
  const sent: Sent[] = [];
  const seen = new Map<Request, Sent>();
  page.on('request', (request) => {
    const url = new URL(request.url());
    if (request.method() === 'GET' || !WRITES.test(url.pathname)) return;
    const entry = { method: request.method(), path: url.pathname, body: request.postData() ?? '', status: 0 };
    seen.set(request, entry);
    sent.push(entry);
  });
  page.on('requestfinished', async (request) => {
    const entry = seen.get(request);
    if (entry) entry.status = (await request.response())?.status() ?? 0;
  });
  return sent;
}

/** The day list's event rows: every button but a group of care handoffs (aria-expanded) and the dinner row. */
function eventRows(page: Page) {
  return page
    .getByTestId('calendar-phone')
    .getByRole('list', { name: 'Events' })
    .getByRole('button')
    .and(page.locator(':not([aria-expanded])'))
    .filter({ hasNotText: 'Plan dinner' });
}

/** Goes through the screens once online, with their sheets and editors, so the dev worker keeps everything the offline pass needs. */
async function rehearse(page: Page): Promise<void> {
  const tabs = page.getByTestId('phone-tabs');
  // Calendar: the New event sheet and an event's details.
  await page.getByRole('button', { name: 'Next week' }).click();
  await page.getByRole('button', { name: 'Previous week' }).click();
  await page.getByRole('button', { name: 'New event' }).click();
  await expect(page.getByRole('dialog', { name: 'New event' })).toBeVisible();
  await page.keyboard.press('Escape');
  await expect(page.getByRole('dialog', { name: 'New event' })).toBeHidden();
  // The seed's Monday (the clock is pinned): its care handoffs are a group row that opens in place (PhoneHandoffs), so the first row with no aria-expanded is an event.
  await page.getByRole('button', { name: 'Today' }).click();
  await expect(page.getByTestId('calendar-phone').getByRole('heading', { level: 3 })).toHaveText('Monday 9 November');
  await eventRows(page).first().click();
  await expect(page.getByRole('heading', { name: 'Event', exact: true })).toBeVisible();
  await page.keyboard.press('Escape');
  // People: a card and its editor.
  await tabs.getByRole('link', { name: 'People' }).click();
  await page.getByRole('button', { name: /^Tim/ }).click();
  await page.getByTestId('card-detail').getByRole('button', { name: 'Edit', exact: true }).click();
  await expect(page.getByTestId('card-editor')).toBeVisible();
  await page.getByTestId('card-editor').getByRole('button', { name: 'Cancel' }).click();
  // Mail: the thread, back to the list.
  await tabs.getByRole('link', { name: 'Mail' }).click();
  await expect(page.getByTestId('thread-row').first()).toBeVisible();
  await rowOf(page, THREAD).click();
  await expect(page.getByTestId('message-body')).toBeVisible();
  await page.goBack();
  await expect(page.getByTestId('thread-row').first()).toBeVisible();
}

/** The id of the thread in Jelle's Archive with this subject, or null. */
async function archivedId(request: APIRequestContext, subject: string): Promise<string | null> {
  const token = await tokenFor(request, TEST_USER);
  const response = await request.get('/api/mail/boxes/archive?limit=200', { headers: { Authorization: token } });
  const body: unknown = await response.json();
  const threads = typeof body === 'object' && body !== null && 'threads' in body && Array.isArray(body.threads) ? body.threads : [];
  for (const t of threads) if (typeof t === 'object' && t !== null && 'subject' in t && t.subject === subject && 'id' in t && typeof t.id === 'string') return t.id;
  return null;
}

test('the phone flows work with no network and the server holds every write once, in order, when it is back', async ({ browser, request }) => {
  test.setTimeout(240_000);
  const context = await browser.newContext({ storageState: STORAGE_STATE, viewport: { width: 375, height: 812 }, hasTouch: true });
  const page = await context.newPage();
  const sent = watchWrites(page);
  const title = unique('Offline event');
  const renamed = `${title} (moved)`;
  const note = unique('Offline note');
  const auth = { Authorization: await tokenFor(request, TEST_USER) };

  try {
    // Signed in: the worker takes control and the device finishes its warm-up.
    await openSignedIn(page, '/calendar');
    await page.waitForFunction(() => navigator.serviceWorker.controller !== null);
    await expect.poll(() => warmed(page), { timeout: 30_000 }).toBe(true);
    // One more load under the worker, so it keeps the page the offline reload asks for.
    await page.reload();
    await expect(page.getByTestId('calendar-phone')).toBeVisible();
    await pinClock(page);
    await rehearse(page);
    await page.getByTestId('phone-tabs').getByRole('link', { name: 'Calendar' }).click();
    await expect(page.getByTestId('calendar-phone')).toBeVisible();

    // No network, and a reload: the worker answers the shell and the device the data.
    // The page's clock stays on the seed's Monday (set after the first load): the session token lasts five days, so a page that starts or comes back to the foreground on the Wednesday would count it as expired, and with no network could not start.
    await context.setOffline(true);
    await page.reload();
    await expect(page.getByTestId('calendar-phone')).toBeVisible();
    await expect(page.getByTestId('server-banner')).toHaveText('Offline · changes are kept');

    // Calendar, this week and next.
    const phone = page.getByTestId('calendar-phone');
    const events = phone.getByRole('list', { name: 'Events' });
    // The header names the month; the strip's first day names the week.
    const monday = phone.getByRole('group', { name: 'Days of the week' }).getByRole('button').first();
    await expect(phone.getByRole('heading', { level: 2 })).toHaveText('November 2026');
    await expect(monday).toHaveAccessibleName(/^Monday 9 November/);
    await expect(events.getByRole('button').first()).toBeVisible();
    await phone.getByRole('button', { name: 'Next week' }).click();
    await expect(monday).toHaveAccessibleName(/^Monday 16 November/);
    await expect(events).toBeVisible();
    await expect(phone.getByText('Not on this device yet')).toHaveCount(0);
    await phone.getByRole('button', { name: 'Previous week' }).click();
    await expect(monday).toHaveAccessibleName(/^Monday 9 November/);

    // A new event, then a change to it.
    await page.getByTestId('phone-tabs').getByRole('button', { name: 'New event' }).click();
    const sheet = page.getByRole('dialog', { name: 'New event' });
    await sheet.getByLabel('Title').fill(title);
    await sheet.getByRole('button', { name: 'Add', exact: true }).click();
    await expect(sheet).toBeHidden();
    const row = events.getByRole('button', { name: new RegExp(title) });
    await expect(row).toBeVisible();
    await row.click();
    const field = page.getByRole('textbox', { name: 'Title' });
    await expect(field).toHaveValue(title);
    await field.fill(renamed);
    await field.press('Enter');
    await page.keyboard.press('Escape');
    await expect(events.getByRole('button', { name: new RegExp(`${title} \\(moved\\)`) })).toBeVisible();
    await expect(events.getByRole('button', { name: new RegExp(`${title}$`) })).toHaveCount(0);

    // People: edit a card.
    const tabs = page.getByTestId('phone-tabs');
    await tabs.getByRole('link', { name: 'People' }).click();
    await page.getByRole('button', { name: /^Tim/ }).click();
    await page.getByTestId('card-detail').getByRole('button', { name: 'Edit', exact: true }).click();
    const editor = page.getByTestId('card-editor');
    await editor.getByRole('textbox', { name: 'Notes' }).fill(note);
    await editor.getByRole('button', { name: /^Save/ }).click();
    await expect(page.getByTestId('card-detail')).toContainText(note);

    // Mail: a thread opened before reads, and archives.
    await tabs.getByRole('link', { name: 'Mail' }).click();
    await rowOf(page, THREAD).click();
    await expect(page.getByTestId('message-body')).toBeVisible();
    await expect(page.getByTestId('thread-subject')).toContainText(THREAD);
    await page.getByTestId('thread-actions').getByRole('button', { name: 'More' }).click();
    await page.getByRole('menuitem', { name: /Home mailbox/ }).click();
    await expect(page.getByText('Needs a connection').first()).toBeVisible();
    await page.keyboard.press('Escape');
    await page.getByTestId('thread-actions').getByRole('button', { name: 'Archive' }).click();
    await expect(page.getByTestId('phone-box')).toBeVisible();
    await expect(rowOf(page, THREAD)).toHaveCount(0);

    // Nothing has reached the server.
    expect(sent).toHaveLength(0);

    // The network is back: every write arrives once, in the order it was made.
    await context.setOffline(false);
    await expect.poll(() => archivedId(request, THREAD), { timeout: 60_000 }).not.toBeNull();
    await expect.poll(() => sent.filter((s) => s.status >= 200 && s.status < 300).length, { timeout: 30_000 }).toBeGreaterThanOrEqual(4);
    const done = sent.filter((s) => s.status >= 200 && s.status < 300);
    expect(done.map((s) => `${s.method} ${s.path.replace(/\/[^/]+\/(archive|unarchive)$/, '/ID/$1').replace(/(events|cards)\/[^/]+$/, '$1/ID')}`)).toEqual([
      'POST /api/calendar/events',
      'PATCH /api/calendar/events/ID',
      'PATCH /api/contacts/cards/ID',
      'POST /api/mail/threads/ID/archive',
    ]);
    const contactPath = done[2]?.path ?? '';

    // The server's state: one event with the new name, the card's note, the archive.
    const week: { instances: Array<{ summary: string }> } = await (await request.get('/api/calendar/range?from=2026-11-09&to=2026-11-16&tz=Europe/Amsterdam', { headers: auth })).json();
    expect(week.instances.filter((i) => i.summary === renamed)).toHaveLength(1);
    expect(week.instances.filter((i) => i.summary === title)).toHaveLength(0);
    const card: { notes?: string } = await (await request.get(contactPath, { headers: auth })).json();
    expect(card.notes).toBe(note);
    await expect(page.getByTestId('server-banner')).toBeHidden();
  } finally {
    await context.setOffline(false);
    // Put the seed back.
    const week: { instances: Array<{ summary: string; object: string }> } = await (await request.get('/api/calendar/range?from=2026-11-09&to=2026-11-16&tz=Europe/Amsterdam', { headers: auth })).json();
    for (const made of week.instances.filter((i) => i.summary === renamed || i.summary === title)) await request.delete(`/api/calendar/events/${made.object}`, { headers: auth });
    const edit = sent.find((s) => s.path.startsWith('/api/contacts/cards/') && s.status >= 200 && s.status < 300);
    if (edit) {
      const before: { changes?: { notes?: { from: unknown } } } = JSON.parse(edit.body);
      await request.patch(edit.path, { headers: auth, data: { changes: { notes: { from: note, to: before.changes?.notes?.from ?? null } } } });
    }
    const id = await archivedId(request, THREAD);
    if (id) await request.post(`/api/mail/threads/${id}/unarchive`, { headers: auth, data: {} });
    await context.close();
  }
});
