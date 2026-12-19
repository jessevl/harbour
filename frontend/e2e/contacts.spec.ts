/**
 * @file contacts.spec.ts
 * @description Contacts and the settings pages against the real backend and its seeded household: New contact opens as a person with name parts, phone and e-mail fields, the seed's paste makes the Benali home (the server parses it and matches by key), a card moves to Clubs without changing what a phone fetches, a duplicate is merged, a device password and its QR code show once, the one-time setup profile answers 404 after use, setting Kids to Hidden on Who sees what empties the Kids column of the day preview, and Storage says where everyone's things live. axe runs on the new pages in both themes.
 */
import AxeBuilder from '@axe-core/playwright';
import { expect, test, type Page } from '@playwright/test';
import { adminToken, openSignedIn } from './test-config';

test.use({ viewport: { width: 1440, height: 920 } });

async function open(page: Page, path: string, theme: 'light' | 'dark' = 'light'): Promise<void> {
  await page.addInitScript((value) => {
    window.localStorage.setItem('harbour-settings', JSON.stringify({ state: { theme: value, density: 'comfortable' }, version: 1 }));
  }, theme);
  await openSignedIn(page, path);
}

/** Steps the day preview to a date from wherever it opens (today on the real clock), with its Previous and Next buttons. */
async function goToDay(page: Page, date: string): Promise<void> {
  const today = new Intl.DateTimeFormat('en-CA', { timeZone: 'Europe/Amsterdam' }).format(new Date());
  const days = Math.round((Date.parse(`${date}T00:00:00Z`) - Date.parse(`${today}T00:00:00Z`)) / 86_400_000);
  const button = page.getByRole('button', { name: days < 0 ? 'Previous day' : 'Next day' });
  for (let step = 0; step < Math.abs(days); step += 1) await button.click();
  await expect(page.getByRole('heading', { name: /^Monday 9 November, as each sees it$/i })).toBeVisible();
}

const PASTE = 'Fatima Benali (Yara’s mum, Egeltjes) 0612345678 · fatima@example.org · Kerkstraat 12, Breda';

test('the list shows the folder with its homes and people, and the open home', async ({ page }) => {
  await open(page, '/contacts');
  const pane = page.getByTestId('contacts-pane');
  await pane.getByRole('link', { name: /^School and friends/ }).click();
  await expect(page.getByRole('button', { name: /^The Bakker home/ })).toBeVisible();
  await expect(page.getByRole('button', { name: /^Koos Bakker/ })).toHaveCount(0);
  await page.getByRole('button', { name: /^The Bakker home/ }).click();
  await expect(page.getByTestId('card-detail').getByRole('heading', { name: 'The Bakker home' })).toBeVisible();
  await expect(page.getByTestId('card-detail').getByText('Koos', { exact: true })).toBeVisible();
  await expect(page.getByTestId('card-detail').getByText('Amber', { exact: true })).toBeVisible();
});

test('pasting a message makes the Benali home', async ({ page }) => {
  await open(page, '/contacts/new');
  await page.getByRole('textbox', { name: /Paste a signature/ }).fill(PASTE);
  await expect(page.getByRole('textbox', { name: 'Name', exact: true })).toHaveValue('The Benali home');
  await expect(page.getByTestId('paste-highlights').locator('mark[data-field="email"]')).toHaveText('fatima@example.org');
  await expect(page.getByRole('textbox', { name: 'Member name' })).toHaveCount(2);
  await expect(page.getByRole('textbox', { name: 'Address' })).toHaveValue('Kerkstraat 12, Breda');
  await page.getByRole('button', { name: 'Create the Benali home' }).click();
  await expect(page).toHaveURL(/\/contacts$/);
  await expect(page.getByTestId('card-detail').getByRole('heading', { name: 'The Benali home' })).toBeVisible();
  await expect(page.getByTestId('card-detail').getByText('Fatima', { exact: true })).toBeVisible();
});

test('New contact opens as a person with name parts, phone and e-mail fields', async ({ page }) => {
  await open(page, '/contacts/new');
  await expect(page.getByRole('button', { name: 'A person' })).toHaveAttribute('aria-pressed', 'true');
  await page.getByRole('textbox', { name: 'Name', exact: true }).fill('Eva Smit');
  await expect(page.getByRole('textbox', { name: 'First name' })).toHaveValue('Eva');
  await expect(page.getByRole('textbox', { name: 'Last name' })).toHaveValue('Smit');
  await expect(page.getByRole('textbox', { name: 'phone number' })).toBeVisible();
  await expect(page.getByRole('textbox', { name: 'e-mail address' })).toBeVisible();
  await expect(page.getByRole('combobox', { name: 'Kind of phone number' })).toBeVisible();
});

test('a card moves to Clubs and the counts follow', async ({ page }) => {
  await open(page, '/contacts');
  const pane = page.getByTestId('contacts-pane');
  const clubs = pane.getByRole('link', { name: /^Clubs/ });
  const before = Number(((await clubs.textContent()) ?? '').replace(/\D/g, ''));
  await pane.getByRole('link', { name: /^School and friends/ }).click();
  await page.getByRole('button', { name: /^Tara Jansen/ }).click();
  await page.getByTestId('card-detail').getByRole('combobox', { name: 'Folder' }).click();
  await page.getByRole('option', { name: 'Clubs' }).click();
  await expect(clubs).toContainText(String(before + 1));
  await clubs.click();
  await expect(page.getByRole('button', { name: /^Tara Jansen/ })).toBeVisible();
});

test('a duplicate is merged and leaves the list', async ({ page }) => {
  await open(page, '/contacts/duplicates');
  const group = page.getByRole('region', { name: /^Duplicates: / }).first();
  await expect(group).toContainText('wil@example.org');
  await group.getByRole('button', { name: 'Keep this card, Wil de Vries' }).first().click();
  await expect(page.getByText('No duplicates')).toBeVisible();
});

test('Phones and apps: a device password shows with its QR code once', async ({ page }) => {
  await open(page, '/settings/devices');
  await page.getByRole('button', { name: /^New device password/ }).click();
  const form = page.getByRole('form', { name: 'New device password' });
  await form.getByLabel('Device name').fill('Pixel');
  await form.getByRole('combobox', { name: 'What is it' }).click();
  await page.getByRole('option', { name: 'Android (DAVx⁵)' }).click();
  await form.getByRole('button', { name: 'Make password' }).click();
  const panel = page.getByTestId('new-device');
  await expect(panel.getByTestId('qr-code')).toBeVisible();
  const password = (await panel.getByTestId('field-password').textContent()) ?? '';
  expect(password).toMatch(/^[a-z0-9]+\.[a-z2-7]{32}$/);
  await expect(panel.getByText('This is the only time you will see this password')).toBeVisible();
  await panel.getByRole('button', { name: 'I have copied it' }).click();
  await expect(page.getByTestId('new-device')).toHaveCount(0);
  await expect(page.getByText(password)).toHaveCount(0);
  await expect(page.getByRole('region', { name: 'Devices' }).getByText('Pixel', { exact: true })).toBeVisible();
});

test('Phones and apps: an Apple device explains its companion password', async ({ page }) => {
  await open(page, '/settings/devices');
  await page.getByRole('button', { name: /^New device password/ }).click();
  await page.getByRole('form', { name: 'New device password' }).getByLabel('Device name').fill('iPad');
  await page.getByRole('form', { name: 'New device password' }).getByRole('button', { name: 'Make password' }).click();
  await expect(page.getByTestId('companion-note')).toContainText('Only mine');
  await expect(page.getByRole('region', { name: 'Devices' }).getByText('iPad · Only mine', { exact: true })).toBeVisible();
});

test('Who sees what: Kids set to Hidden empties the Kids column of the preview', async ({ page }) => {
  await open(page, '/settings/sharing');
  await goToDay(page, '2026-11-09');
  const kids = page.getByTestId('preview-role:kid');
  await expect(kids.getByRole('listitem').first()).toContainText('Busy');
  await expect(page.locator('[data-testid^="preview-user:"]').filter({ hasText: 'Mila' })).toContainText('Deep work');
  await page.getByTestId('viewer-role:kid').getByRole('button').click();
  await page.getByRole('radiogroup', { name: 'What Kids sees' }).getByRole('radio', { name: 'Hidden' }).click();
  await expect(kids.getByText('Nothing')).toBeVisible();
  await expect(page.getByRole('radiogroup', { name: 'What Kids sees' }).getByRole('radio', { name: 'Hidden' })).toHaveAttribute('aria-checked', 'true');
  const web = page.getByTestId('viewer-family-page');
  await expect(web).not.toContainText('Comes later');
  await web.getByRole('button').click();
  await expect(web.getByRole('radiogroup', { name: 'What The web sees' }).getByRole('radio', { name: 'Titles' })).toHaveAttribute('aria-checked', 'true');
});

test('Storage says where everything lives, and Phones and apps gives the DAV address', async ({ page }) => {
  await open(page, '/settings/storage');
  const rows = page.getByRole('region', { name: 'Where everything lives' });
  await rows.getByRole('button', { name: 'Nina' }).click();
  await expect(rows.getByRole('group', { name: 'Nina' })).toContainText('Family book only');
  await rows.getByRole('button', { name: 'Jelle' }).click();
  await expect(rows.getByRole('group', { name: 'Jelle' })).toContainText('IMAP');
  await open(page, '/settings/devices');
  await expect(page.getByRole('region', { name: 'Use Harbour in other apps' })).toContainText('/dav/');
});

for (const path of ['/contacts', '/contacts/new', '/contacts/duplicates', '/settings/sharing', '/settings/devices', '/settings/people', '/settings/storage']) {
  for (const theme of ['light', 'dark'] as const) {
    test(`axe finds nothing serious on ${path} (${theme})`, async ({ page }) => {
      await open(page, path, theme);
      await page.waitForTimeout(600);
      await page.evaluate(() => document.fonts.ready);
      const results = await new AxeBuilder({ page }).analyze();
      const serious = results.violations.filter((v) => v.impact === 'serious' || v.impact === 'critical').map((v) => `${v.id}: ${v.nodes.map((n) => n.target.join(' ')).join('; ')}`);
      expect(serious).toEqual([]);
    });
  }
}

test('the server parses the seed’s message and matches existing cards by key', async ({ request }) => {
  const headers = { Authorization: await adminToken(request) };
  const books: Array<{ id: string; folders: Array<{ id: string; name: string }> }> = await (await request.get('/api/contacts/books', { headers })).json();
  const family = books[0];
  if (!family) throw new Error('No Family book');
  const parsed = await request.post('/api/contacts/parse', { headers, data: { text: PASTE.replace('fatima@example.org', 'nobody-yet@example.org').replace('0612345678', '0687654321') } });
  expect(parsed.status()).toBe(200);
  const home: { kind: string; home?: { name: { full: string } }; members?: Array<{ role: string }>; spans: Array<{ field: string; text: string }>; matches: string[] } = await parsed.json();
  expect(home.kind).toBe('home');
  expect(home.home?.name.full).toBe('The Benali home');
  expect(home.spans.find((span) => span.field === 'email')?.text).toBe('nobody-yet@example.org');
  expect(home.matches).toEqual([]);
  // An address the book already has makes the match: the same person, found by key.
  const again = await request.post('/api/contacts/parse', { headers, data: { text: 'Wil de Vries wil@example.org' } });
  const found: { matches: string[] } = await again.json();
  expect(found.matches.length).toBeGreaterThanOrEqual(1);
});

test('a card moved to Clubs changes nothing a phone fetches', async ({ request }) => {
  const headers = { Authorization: await adminToken(request) };
  const books: Array<{ id: string; davPath: string; folders: Array<{ id: string; name: string }> }> = await (await request.get('/api/contacts/books', { headers })).json();
  const family = books[0];
  const clubs = family?.folders.find((folder) => folder.name === 'Clubs');
  if (!family || !clubs) throw new Error('The Family book or its Clubs folder is missing');
  const device = await request.post('/api/devices', { headers, data: { name: 'Phone probe', platform: 'android' } });
  const secret: { username: string; password: string } = await device.json();
  const basic = { Authorization: `Basic ${Buffer.from(`${secret.username}:${secret.password}`).toString('base64')}` };
  const token = async () => {
    const answer = await request.fetch(family.davPath, { method: 'PROPFIND', headers: { ...basic, Depth: '0', 'Content-Type': 'application/xml' }, data: '<?xml version="1.0"?><propfind xmlns="DAV:"><prop><sync-token/></prop></propfind>' });
    expect(answer.status()).toBe(207);
    return /<D:sync-token>([^<]+)<\/D:sync-token>/.exec(await answer.text())?.[1] ?? '';
  };
  const changes: { upserts: Array<{ id: string; etag: string; folder: string; name: { full: string } }> } = await (await request.get(`/api/contacts/changes?book=${family.id}&since=`, { headers })).json();
  const card = changes.upserts.find((candidate) => candidate.name.full === 'Amber Bakker') ?? changes.upserts.find((candidate) => candidate.folder !== clubs.id);
  if (!card) throw new Error('No card to move');
  const before = await token();
  const moved = await request.patch(`/api/contacts/cards/${card.id}`, { headers, data: { folder: clubs.id } });
  expect(moved.ok()).toBe(true);
  const after: { card: { etag: string; folder: string } } = await moved.json();
  expect(after.card.folder).toBe(clubs.id);
  expect(after.card.etag).toBe(card.etag);
  // The book's token moves (the app's sync sees the new folder), and a phone syncing from the old token is told of the card again, with the ETag it already has: nothing to fetch.
  const report = await request.fetch(family.davPath, {
    method: 'REPORT',
    headers: { ...basic, 'Content-Type': 'application/xml' },
    data: `<?xml version="1.0"?><sync-collection xmlns="DAV:"><sync-token>${before}</sync-token><sync-level>1</sync-level><prop><getetag/></prop></sync-collection>`,
  });
  expect(report.status()).toBe(207);
  const text = (await report.text()).replaceAll('&#34;', '"');
  expect(text).toContain(card.etag);
});

test('the one-time setup profile downloads once and answers 404 after', async ({ request }) => {
  const headers = { Authorization: await adminToken(request) };
  const made = await request.post('/api/devices', { headers, data: { name: 'Setup iPhone', platform: 'ios' } });
  const body: { profileUrl: string } = await made.json();
  expect(body.profileUrl).toContain('/api/devices/setup/');
  const path = new URL(body.profileUrl).pathname;
  const first = await request.get(path);
  expect(first.status()).toBe(200);
  expect(first.headers()['content-type']).toContain('apple');
  expect((await request.get(path)).status()).toBe(404);
});
