/**
 * @file device-owner.spec.ts
 * @description What a browser keeps belongs to the person who was signed in: Jelle adds a card to his own book, signs in on a fresh browser (not the saved session the other specs share, which his sign-out would end), opens Contacts, the Calendar and Mail so the device keeps them, and signs out; the device holds none of it afterwards. Nina signs in on the same browser, searches Contacts for the card and does not find it, and the device's tables hold none of Jelle's cards, calendar weeks or sealed mail.
 */
import { expect, test, type Page } from '@playwright/test';
import { TEST_USER, adminToken, login } from './test-config';

test.describe.configure({ mode: 'serial' });
// Jelle signs in on his own here: signing out ends the browser's session at the server, and the saved session is shared by every spec of the worker.
test.use({ viewport: { width: 1440, height: 920 }, storageState: { cookies: [], origins: [] } });

const OTHER_ADULT = { email: 'mila@harbour.test', password: TEST_USER.password };
const NAME = `Zebulon Privé ${Date.now()}`;

/**
 * How many records each table of the device's database holds. The server's public settings (`answers` under "config": its name, version and
 * address, the same for everyone) are not counted: the signed-out page fetches and keeps them for the sign-in screen, and the next sign-in empties
 * them with the rest (deviceOwner.ts claimDevice). Whether the poll after the sign-out saw the device before or after that fetch was a race.
 */
async function deviceCounts(page: Page): Promise<Record<string, number>> {
  return page.evaluate(
    () =>
      new Promise<Record<string, number>>((resolve) => {
        const open = indexedDB.open('harbour-offline');
        open.onerror = () => resolve({});
        open.onsuccess = () => {
          const db = open.result;
          const names = Array.from(db.objectStoreNames).filter((n) => n !== 'meta');
          const out: Record<string, number> = {};
          if (names.length === 0) {
            db.close();
            resolve(out);
            return;
          }
          const tx = db.transaction(names);
          for (const name of names) {
            const keys = tx.objectStore(name).getAllKeys();
            keys.onsuccess = () => {
              out[name] = keys.result.filter((key) => !(name === 'answers' && key === 'config')).length;
            };
          }
          tx.oncomplete = () => {
            db.close();
            resolve(out);
          };
        };
      }),
  );
}

test('Nina finds none of what Jelle kept on this browser', async ({ page, request }) => {
  const headers = { Authorization: await adminToken(request) };
  const books: Array<{ id: string; family: boolean; readOnly?: boolean }> = await (await request.get('/api/contacts/books', { headers })).json();
  const mine = books.find((b) => !b.family && !b.readOnly);
  if (!mine) throw new Error('Jelle has no book of his own');
  const created = await request.post('/api/contacts/cards', { headers, data: { book: mine.id, card: { kind: 'individual', name: { full: NAME } } } });
  expect(created.ok()).toBe(true);
  const card: { id: string } = await created.json();

  try {
    // Jelle: the device keeps his card, a calendar week and mail.
    await login(page);
    await page.goto('/contacts');
    const search = page.getByRole('searchbox', { name: 'Search contacts' }).first();
    await search.fill(NAME);
    await expect(page.getByRole('button', { name: new RegExp(NAME) }).first()).toBeVisible();
    await page.goto('/calendar');
    await expect(page.getByRole('navigation', { name: 'Sections' }).first()).toBeVisible();
    await page.goto('/mail');
    await expect(page.getByRole('navigation', { name: 'Sections' }).first()).toBeVisible();
    await expect.poll(async () => (await deviceCounts(page)).cards ?? 0).toBeGreaterThan(0);
    await expect.poll(async () => (await deviceCounts(page)).windows ?? 0).toBeGreaterThan(0);

    // Jelle signs out: the page restarts and the device holds none of it.
    // A mark on this page tells the restarted page from it: the sign-in screen shows before the device is emptied and the page reloads, and a
    // read or a navigation in between races the reload (the count may still see Jelle's tables, Mila's sign-in page is aborted under it).
    await page.evaluate(() => {
      (window as unknown as { beforeSignOut?: boolean }).beforeSignOut = true;
    });
    await page.getByRole('button', { name: /^Account \(/ }).first().click();
    await page.getByRole('button', { name: 'Sign out' }).click();
    await expect.poll(() => page.evaluate(() => (window as unknown as { beforeSignOut?: boolean }).beforeSignOut !== true).catch(() => false)).toBe(true);
    await expect(page.getByLabel(/email address/i)).toBeVisible();
    await expect
      .poll(async () => {
        // The page restarts after sign-out; a read that lands in the middle of the reload is tried again.
        try {
          return Object.values(await deviceCounts(page)).reduce((a, b) => a + b, 0);
        } catch {
          return -1;
        }
      })
      .toBe(0);

    // Mila signs in on the same browser and finds none of it.
    await login(page, OTHER_ADULT);
    await page.goto('/contacts');
    await page.getByRole('searchbox', { name: 'Search contacts' }).first().fill(NAME);
    await expect(page.getByRole('button', { name: new RegExp(NAME) })).toHaveCount(0);
    const found = await page.evaluate(
      (name) =>
        new Promise<boolean>((resolve) => {
          const open = indexedDB.open('harbour-offline');
          open.onsuccess = () => {
            const read = open.result.transaction('cards').objectStore('cards').getAll();
            read.onsuccess = () => {
              open.result.close();
              resolve(JSON.stringify(read.result).includes(name));
            };
          };
        }),
      NAME,
    );
    expect(found).toBe(false);
  } finally {
    await request.delete(`/api/contacts/cards/${card.id}`, { headers });
  }
});
