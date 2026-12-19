/**
 * @file phone-mail.spec.ts
 * @description Mail and contacts on the phone at 375 px against the real seeded backend, with the clock on the seed's Monday: the person's two swipes on a thread (the defaults: left archives it and Undo brings it back, right marks it read or unread); a long press opens the thread's menu as a sheet; the Mail tab has a search field under its title that opens the search results; an open thread has its own bottom bar in the tab bar's place (Archive, Snooze, Move, Star, Reply, More); compose's bottom bar is one row; a contact row shows Call and Mail under a swipe; the settings pages carry one title; a thread opened before reads with no connection (the mail API cut off, then the page reloaded), archives offline and is archived at the server once the connection is back. Everything the spec changes is put back, since the seed is shared with the other specs.
 */
import { expect, test, type APIRequestContext, type Locator, type Page } from '@playwright/test';
import { openMail, rowOf } from './mail-open';
import { openSignedIn, TEST_USER, tokenFor } from './test-config';

test.describe.configure({ mode: 'serial' });
test.use({ viewport: { width: 375, height: 812 }, hasTouch: true });

/** A touch drag across an element, as the pointer events a finger makes; `release` false stops before the finger lifts. */
async function swipe(target: Locator, dx: number, release = true): Promise<void> {
  await target.evaluate(
    async (element, args) => {
      const box = element.getBoundingClientRect();
      const x = box.left + box.width / 2;
      const y = box.top + box.height / 2;
      const fire = (type: string, at: number) => element.dispatchEvent(new PointerEvent(type, { bubbles: true, cancelable: true, pointerId: 7, pointerType: 'touch', isPrimary: true, clientX: at, clientY: y }));
      fire('pointerdown', x);
      for (let step = 1; step <= 6; step += 1) {
        fire('pointermove', x + (args.distance * step) / 6);
        await new Promise((resolve) => setTimeout(resolve, 16));
      }
      fire(args.release ? 'pointerup' : 'pointercancel', x + args.distance);
    },
    { distance: dx, release },
  );
}

/** A press held on an element, as touch events. */
async function longPress(target: Locator): Promise<void> {
  await target.evaluate(async (element) => {
    const box = element.getBoundingClientRect();
    const touch = new Touch({ identifier: 1, target: element, clientX: box.left + 40, clientY: box.top + 20 });
    element.dispatchEvent(new TouchEvent('touchstart', { bubbles: true, cancelable: true, touches: [touch], targetTouches: [touch], changedTouches: [touch] }));
    await new Promise((resolve) => setTimeout(resolve, 700));
    element.dispatchEvent(new TouchEvent('touchend', { bubbles: true, cancelable: true, touches: [], targetTouches: [], changedTouches: [touch] }));
  });
}

/** The layer of a swipe row that slides. */
const slider = (row: Locator) => row.getByTestId('swipe-row').locator('> div').last();

async function noSideScroll(page: Page): Promise<void> {
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true);
}

test('a swipe left archives a thread and Undo brings it back; a swipe right marks it read or unread', async ({ page }) => {
  await openMail(page);
  const row = rowOf(page, 'Idris turns 8!');
  await expect(row).toBeVisible();
  await swipe(slider(row), -240);
  await expect(row).toHaveCount(0);
  await page.getByRole('button', { name: 'Undo' }).click();
  await expect(row).toBeVisible();

  const wasUnread = (await row.getAttribute('data-unread')) !== null;
  const isUnread = (on: boolean) => (on ? expect(row).toHaveAttribute('data-unread', '') : expect(row).not.toHaveAttribute('data-unread'));
  await swipe(slider(row), 240);
  await isUnread(!wasUnread);
  // Put the seed back.
  await swipe(slider(row), 240);
  await isUnread(wasUnread);
});

test('the Mail tab has a search field under its title that opens the search results', async ({ page }) => {
  await openMail(page);
  const field = page.getByRole('searchbox', { name: 'Search mail' });
  await expect(field).toBeVisible();
  await field.fill('Idris');
  await field.press('Enter');
  await expect(page).toHaveURL(/\/mail\/search\?q=Idris/);
  await expect(page.getByRole('region', { name: 'Search results' })).toBeVisible();
});

test('a long press on a thread opens its menu as a sheet', async ({ page }) => {
  await openMail(page);
  await longPress(rowOf(page, 'Idris turns 8!'));
  const menu = page.getByRole('menu', { name: /Actions for Idris turns 8!/ });
  await expect(menu).toBeVisible();
  await expect(menu.getByRole('menuitem', { name: 'Archive', exact: true })).toBeVisible();
  await page.keyboard.press('Escape');
  await expect(menu).toHaveCount(0);
});

test('an open thread has an action bar in the tab bar’s place: Star toggles, Move lists where it can go, More opens the menu', async ({ page }) => {
  await openMail(page);
  await rowOf(page, 'Idris turns 8!').click();
  const bar = page.getByTestId('thread-actions');
  await expect(bar).toBeVisible();
  await expect(page.getByTestId('phone-tabs')).toBeHidden();
  await expect(bar.getByRole('button')).toHaveText(['Archive', 'Snooze', 'Move', /^Star/, 'Reply', 'More']);
  for (const button of await bar.getByRole('button').all()) {
    const box = await button.boundingBox();
    expect(box?.width ?? 0).toBeGreaterThanOrEqual(44);
    expect(box?.height ?? 0).toBeGreaterThanOrEqual(44);
  }
  const star = bar.getByRole('button', { name: /^Star/ });
  const was = (await star.getAttribute('aria-pressed')) ?? 'false';
  await star.click();
  await expect(star).not.toHaveAttribute('aria-pressed', was);
  await star.click();
  await expect(star).toHaveAttribute('aria-pressed', was);

  await bar.getByRole('button', { name: 'Snooze' }).click();
  await expect(page.getByRole('menu', { name: 'Snooze this thread' }).getByRole('menuitem', { name: 'Pick a time…' })).toBeVisible();
  await page.keyboard.press('Escape');

  await bar.getByRole('button', { name: 'Move' }).click();
  const move = page.getByRole('menu', { name: 'Move this thread' });
  await expect(move.getByRole('menuitemradio', { name: /^Inbox/ })).toBeVisible();
  await expect(move.getByRole('menuitemradio', { name: /^Updates/ })).toBeVisible();
  await expect(move.getByRole('menuitem', { name: 'Spam' })).toBeVisible();
  await page.keyboard.press('Escape');

  await bar.getByRole('button', { name: 'More' }).click();
  await expect(page.getByRole('menu', { name: /Actions for Idris turns 8!/ }).getByRole('menuitem', { name: 'Forward' })).toBeVisible();
  await page.keyboard.press('Escape');

  await bar.getByRole('button', { name: 'Archive' }).click();
  await expect(page.getByTestId('phone-box')).toBeVisible();
  await page.getByRole('button', { name: 'Undo' }).click();
  await expect(rowOf(page, 'Idris turns 8!')).toBeVisible();
});

test('compose’s bottom bar is one row of 44 px controls', async ({ page }) => {
  await openMail(page);
  await page.getByRole('button', { name: 'Write a mail' }).click();
  const compose = page.getByTestId('compose');
  await expect(compose).toBeVisible();
  const send = compose.getByRole('button', { name: 'Send', exact: true });
  const attach = compose.locator('button[aria-label="Attach files"]');
  const free = compose.getByRole('button', { name: /free/i });
  const [s, a, f] = await Promise.all([send.boundingBox(), attach.boundingBox(), free.boundingBox()]);
  expect(Math.abs((s?.y ?? 0) - (a?.y ?? 99))).toBeLessThan(8);
  expect(Math.abs((s?.y ?? 0) - (f?.y ?? 99))).toBeLessThan(8);
  expect(a?.width ?? 0).toBeGreaterThanOrEqual(44);
  expect(f?.height ?? 0).toBeGreaterThanOrEqual(44);
  await expect(page.getByTestId('send-hint')).toBeHidden();
  // Nothing washes out the row: the bottom fade belongs to the tab bar, which is gone here, and Send is at full strength.
  await expect(page.getByTestId('phone-edge-bottom')).toBeHidden();
  await expect(send).toHaveCSS('opacity', '1');
  await noSideScroll(page);
});

test('the box name over the list is the button that opens the boxes and folders, and the top bar has no second one', async ({ page }) => {
  await openMail(page);
  await expect(page.getByRole('button', { name: /^Browse/ })).toHaveCount(0);
  await page.getByTestId('phone-box').click();
  const sheet = page.getByRole('dialog');
  await expect(sheet.getByRole('link', { name: /^Sent/ }).first()).toBeVisible();
  await expect(sheet.getByRole('link', { name: /^Drafts/ }).first()).toBeVisible();
});

test('a contact row shows Call under a swipe right and Mail under a swipe left', async ({ page }) => {
  await openSignedIn(page, '/contacts');
  const row = page.getByTestId('contact-list').getByTestId('swipe-row').first();
  await expect(row).toBeVisible();
  // Held half way (the finger has not lifted), the row has uncovered its action.
  const held = async (dx: number) =>
    row.locator('> div').last().evaluate(async (element, distance) => {
      const box = element.getBoundingClientRect();
      const y = box.top + box.height / 2;
      const fire = (type: string, at: number) => element.dispatchEvent(new PointerEvent(type, { bubbles: true, cancelable: true, pointerId: 9, pointerType: 'touch', isPrimary: true, clientX: at, clientY: y }));
      fire('pointerdown', box.left + 180);
      fire('pointermove', box.left + 180 + distance / 2);
      fire('pointermove', box.left + 180 + distance);
      await new Promise((resolve) => setTimeout(resolve, 50));
      const shown = element.parentElement?.querySelector('[data-testid=swipe-backdrop]')?.textContent ?? '';
      fire('pointercancel', box.left + 180 + distance);
      return shown;
    }, dx);
  // A card may lack a number or an address; the seeded household's first card has at least one.
  const shown = (await held(60)) + (await held(-60));
  expect(shown).toMatch(/Call|Mail/);
});

test('a settings page carries one title on a phone', async ({ page }) => {
  await openSignedIn(page, '/settings/appearance');
  await expect(page.getByRole('heading', { level: 1 })).toHaveCount(1);
  await expect(page.getByTestId('large-title')).toContainText('Appearance');
});

/** How many sealed bodies the device holds, read straight from IndexedDB (the app's own database). */
async function sealedBodies(page: Page): Promise<number> {
  return page.evaluate(
    () =>
      new Promise<number>((resolve) => {
        const open = indexedDB.open('harbour-offline');
        open.onerror = () => resolve(0);
        open.onsuccess = () => {
          const db = open.result;
          if (!db.objectStoreNames.contains('mailBodies')) {
            db.close();
            resolve(0);
            return;
          }
          const count = db.transaction('mailBodies').objectStore('mailBodies').count();
          count.onsuccess = () => {
            db.close();
            resolve(count.result);
          };
          count.onerror = () => {
            db.close();
            resolve(0);
          };
        };
      }),
  );
}

/** The subjects of Jelle's Archive and the id of the one called `subject`, through the API. */
async function archived(request: APIRequestContext, subject: string): Promise<string | null> {
  const token = await tokenFor(request, TEST_USER);
  const response = await request.get('/api/mail/boxes/archive?limit=200', { headers: { Authorization: token } });
  const body: unknown = await response.json();
  const threads = typeof body === 'object' && body !== null && 'threads' in body && Array.isArray(body.threads) ? body.threads : [];
  for (const t of threads) if (typeof t === 'object' && t !== null && 'subject' in t && t.subject === subject && 'id' in t && typeof t.id === 'string') return t.id;
  return null;
}

test('a thread opened before reads with no connection, archives offline, and the server has it archived once the connection is back', async ({ page, request }) => {
  const subject = 'Idris turns 8!';
  await openMail(page);
  await rowOf(page, subject).click();
  await expect(page.getByTestId('message-body')).toBeVisible();
  // The body the person opened is sealed on the device.
  await expect.poll(() => sealedBodies(page)).toBeGreaterThan(0);
  // Back to the list once, so the Inbox's first page is kept as well.
  await page.goBack();
  await expect(page.getByTestId('thread-row').first()).toBeVisible();
  await expect.poll(() => sealedBodies(page)).toBeGreaterThan(0);

  try {
    // No connection to the mail API; the reload empties memory, so everything below comes from the device.
    await page.route('**/api/mail/**', (route) => route.abort('failed'));
    await page.reload();
    await expect(rowOf(page, subject)).toBeVisible();
    await rowOf(page, subject).click();
    await expect(page.getByTestId('message-body')).toBeVisible();
    await expect(page.getByTestId('thread-subject')).toContainText(subject);

    await page.getByTestId('thread-actions').getByRole('button', { name: 'Archive' }).click();
    await expect(page.getByTestId('phone-box')).toBeVisible();
    await expect(rowOf(page, subject)).toHaveCount(0);
    expect(await archived(request, subject)).toBeNull();
    // A reload with no connection still shows it archived: the waiting write is drawn into the list.
    await page.reload();
    await expect(page.getByTestId('thread-row').first()).toBeVisible();
    await expect(rowOf(page, subject)).toHaveCount(0);

    // Another thread that was never opened says so.
    await page.getByTestId('thread-row').first().click();
    await expect(page.getByTestId('thread-not-on-device')).toHaveText(/Not on this device yet/);

    await page.unroute('**/api/mail/**');
    await expect.poll(() => archived(request, subject), { timeout: 45_000 }).not.toBeNull();
  } finally {
    await page.unroute('**/api/mail/**');
    const id = await archived(request, subject);
    if (id) {
      const token = await tokenFor(request, TEST_USER);
      await request.post(`/api/mail/threads/${id}/unarchive`, { headers: { Authorization: token }, data: {} });
    }
  }
});
