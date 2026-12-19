/**
 * @file notifications.spec.ts
 * @description Push in the app on the seeded household: a device with Event reminders on is told when an alarm comes due, once (the server clock stands at 07:42 on Monday 9 November). The browser's permission and `pushManager.subscribe` are stood in for through an init script (a subscription made on the fake push service, `/api/fake/push/subscriptions`), so the spec needs no service worker. Jelle turns this device on in Settings › Notifications, switches New mail on, a new mail arrives in his mailbox (`/api/fake/mail/deliver`), and the fake push service holds a notice with the sender and subject. Turning the device off removes it.
 */
import { expect, test } from '@playwright/test';
import { openSignedIn, tokenFor } from './test-config';

test.use({ viewport: { width: 1280, height: 900 } });

interface FakeSubscription {
  endpoint: string;
  p256dh: string;
  auth: string;
}

function isFakeSubscription(data: unknown): data is FakeSubscription {
  return typeof data === 'object' && data !== null && 'endpoint' in data && 'p256dh' in data && 'auth' in data;
}

test('turning on New mail on this device makes a new mail notify with sender and subject', async ({ page, request }) => {
  const headers = { Authorization: await tokenFor(request) };
  const made: unknown = await (await request.post('/api/fake/push/subscriptions', { headers })).json();
  if (!isFakeSubscription(made)) throw new Error('The fake push service gave no subscription');
  const sub = made;

  // The browser's side: permission granted, and a registration whose pushManager hands out the fake subscription.
  await page.addInitScript((fake) => {
    let current: unknown = null;
    const subscription = {
      endpoint: fake.endpoint,
      toJSON: () => ({ endpoint: fake.endpoint, keys: { p256dh: fake.p256dh, auth: fake.auth } }),
      unsubscribe: async () => {
        current = null;
        return true;
      },
    };
    const registration = {
      pushManager: {
        subscribe: async () => {
          current = subscription;
          return subscription;
        },
        getSubscription: async () => current,
      },
    };
    Object.defineProperty(Notification, 'permission', { get: () => 'granted' });
    Notification.requestPermission = async () => 'granted';
    Object.defineProperty(navigator.serviceWorker, 'ready', { get: () => Promise.resolve(registration) });
    navigator.serviceWorker.getRegistration = async () => registration as unknown as ServiceWorkerRegistration;
  }, sub);

  await openSignedIn(page, '/settings/notifications');
  const device = page.getByRole('switch', { name: 'Notifications on this device' });
  await device.click();
  await expect(page.getByTestId('notifications-on')).toBeVisible();
  const mail = page.getByRole('switch', { name: 'New mail' });
  await expect(mail).toHaveAttribute('aria-checked', 'false');
  const saved = page.waitForResponse((r) => r.url().includes('/api/push/subscriptions/') && r.request().method() === 'PATCH');
  await mail.click();
  await saved;
  await expect(mail).toHaveAttribute('aria-checked', 'true');

  // The seeded mailbox has to have synced once (a first index tells nothing) before new mail is news.
  await expect
    .poll(async () => {
      const accounts: unknown = await (await request.get('/api/mail/accounts', { headers })).json();
      return Array.isArray(accounts) && accounts.some((a) => typeof a === 'object' && a !== null && 'address' in a && a.address === 'jelle@harbour.test' && 'state' in a && a.state === 'ok');
    })
    .toBe(true);
  const subject = `Pick-up on Friday ${Date.now()}`;
  const delivered = await request.post('/api/fake/mail/deliver', { headers, data: { to: 'jelle@harbour.test', from: 'koos@bakker.test', fromName: 'Koos', subject, body: 'Can you take them?' } });
  expect(delivered.status()).toBe(204);

  await expect
    .poll(async () => {
      const got: unknown = await (await request.get(`/api/fake/push/received?endpoint=${encodeURIComponent(sub.endpoint)}`, { headers })).json();
      return Array.isArray(got) ? got.filter((m) => typeof m === 'object' && m !== null && 'kind' in m && m.kind === 'mail' && 'title' in m).map((m) => ('title' in m ? m.title : '')) : [];
    }, { timeout: 30_000 })
    .toContain(`Koos: ${subject}`);

  await device.click();
  await expect(device).toHaveAttribute('aria-checked', 'false');
  await expect(page.getByTestId('notifications-on')).toHaveCount(0);
});

test('a device with Event reminders on is told when an alarm comes due, once', async ({ request }) => {
  test.setTimeout(240_000); // the job runs once a minute, and a second run is awaited
  const headers = { Authorization: await tokenFor(request) };
  const made: unknown = await (await request.post('/api/fake/push/subscriptions', { headers })).json();
  if (!isFakeSubscription(made)) throw new Error('The fake push service gave no subscription');
  const added = await request.post('/api/push/subscriptions', { headers, data: { endpoint: made.endpoint, keys: { p256dh: made.p256dh, auth: made.auth }, label: 'Reminder phone' } });
  expect(added.status()).toBe(201);
  const id = ((await added.json()) as { id: string }).id;
  const chosen = await request.patch(`/api/push/subscriptions/${id}`, { headers, data: { kinds: ['reminder'] } });
  expect(chosen.ok()).toBe(true);

  // The server's clock stands at Monday 9 November, 07:42: an event at 08:00 with an alarm 19 minutes before has just come due.
  const title = `Swim lesson ${Date.now()}`;
  const name = `Reminders ${Date.now()}`;
  const calendar = await request.post('/api/calendar/collections', { headers, data: { name, hue: 'green' } });
  expect(calendar.status()).toBe(201);
  const collection = ((await calendar.json()) as { id: string }).id;
  const event = await request.post('/api/calendar/events', {
    headers,
    data: { collection, event: { summary: title, location: 'The pool', start: { dateTime: '2026-11-09T08:00:00', tzid: 'Europe/Amsterdam' }, end: { dateTime: '2026-11-09T09:00:00', tzid: 'Europe/Amsterdam' }, reminders: [{ id: 'r1', trigger: '-PT19M' }] } },
  });
  expect(event.status()).toBe(201);

  const received = async (): Promise<string[]> => {
    const got: unknown = await (await request.get(`/api/fake/push/received?endpoint=${encodeURIComponent(made.endpoint)}`, { headers })).json();
    return Array.isArray(got) ? got.filter((m) => typeof m === 'object' && m !== null && 'kind' in m && m.kind === 'reminder' && 'title' in m && 'body' in m).map((m) => `${'title' in m ? m.title : ''} | ${'body' in m ? m.body : ''}`) : [];
  };
  await expect.poll(received, { timeout: 90_000 }).toContain(`${title} | 08:00 · The pool`);
  // The job runs every minute with the clock still at 07:42; the claim keeps it to one notice.
  await new Promise((resolve) => setTimeout(resolve, 65_000));
  expect((await received()).filter((m) => m.startsWith(title))).toHaveLength(1);

  await request.delete(`/api/calendar/collections/${collection}`, { headers, data: { name } });
  await request.delete(`/api/push/subscriptions/${id}`, { headers });
});
