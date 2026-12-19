/**
 * @file connectors-flow.spec.ts
 * @description Settings › Connected accounts, Calendars (the work feed) and Storage against the fake household and the in-process provider fakes: Jelle sets the Microsoft client ID; Mila connects Outlook (the device code is shown, the fake approves, the calendar is copied and the contacts are moved) and her connection's row opens its panel; Jelle sees it from Storage and cannot change it; a revoke at the fake turns the sync dot to error, the dot opens that connection with Reconnect, and reconnecting clears it; Disconnect with and without keeping the copies; iCloud with an app password; a work feed is added, shows "Up to date", and History says "Unchanged · 304". Every change is undone through the API, since the seed is shared with the other specs.
 */
import { expect, test, type APIRequestContext, type Browser, type BrowserContext, type Page } from '@playwright/test';
import { login, openSignedIn, STORAGE_STATE, TEST_USER, tokenFor } from './test-config';

test.describe.configure({ mode: 'serial' });
test.use({ viewport: { width: 1440, height: 900 } });
test.setTimeout(150_000);

const MILA = { email: 'mila@harbour.test', password: TEST_USER.password };
const WORK_FEED = 'https://outlook.office365.com/owa/calendar/fake0000/calendar.ics';

interface ConnectorRow {
  id: string;
  user: string;
  provider: string;
  state: string;
  collections: Array<{ kind: string }>;
}

let milaState: Awaited<ReturnType<BrowserContext['storageState']>>;

/** Mila's page: she signs in once for the whole file (the server allows five password sign-ins a minute). */
async function asMila(browser: Browser): Promise<Page> {
  const context = await browser.newContext({ storageState: milaState, viewport: { width: 1440, height: 900 } });
  return context.newPage();
}

async function milaHeaders(request: APIRequestContext) {
  return { Authorization: await tokenFor(request, MILA) };
}

/** The person's own connectors (the list also carries the other adults' short forms). */
async function connectorsOf(request: APIRequestContext, person: typeof MILA): Promise<ConnectorRow[]> {
  const token = await tokenFor(request, person);
  const response = await request.get('/api/connectors', { headers: { Authorization: token } });
  expect(response.ok()).toBe(true);
  const body: unknown = await response.json();
  const rows: ConnectorRow[] = Array.isArray(body) ? body : [];
  const payload: unknown = JSON.parse(Buffer.from(token.split('.')[1] ?? '', 'base64url').toString('utf8'));
  const id = typeof payload === 'object' && payload !== null && 'id' in payload && typeof payload.id === 'string' ? payload.id : '';
  return rows.filter((row) => row.user === id);
}

async function fake(request: APIRequestContext, provider: string, action: string) {
  const response = await request.post(`/api/fake/connectors/${provider}/${action}`, { headers: await milaHeaders(request) });
  expect(response.status(), `${provider} ${action}`).toBe(204);
}

/** Removes every connector Mila has (and the copies), whatever state a failed run left it in. */
async function cleanMila(request: APIRequestContext) {
  const headers = await milaHeaders(request);
  for (const c of await connectorsOf(request, MILA)) await request.delete(`/api/connectors/${c.id}`, { headers, data: { keep: false } });
}

test.beforeAll(async ({ browser, request }) => {
  test.setTimeout(120_000);
  const context = await browser.newContext({ storageState: { cookies: [], origins: [] } });
  const page = await context.newPage();
  await login(page, MILA);
  milaState = await context.storageState();
  await context.close();
  await fake(request, 'microsoft', 'up');
  await cleanMila(request);
});

test.afterAll(async ({ request }) => {
  await cleanMila(request);
  await fake(request, 'microsoft', 'approve').catch(() => undefined);
});

/** A way in on Connected accounts; its row opens the card in place. */
function connectRow(page: Page, name: 'Microsoft' | 'iCloud') {
  return page.getByRole('region', { name: 'Connect an account' }).getByRole('button', { name: new RegExp(`^${name}`) });
}

/** The row of one's own connection (it opens the connection's panel in place). */
function connectionRow(page: Page) {
  return page.getByTestId('connection').getByRole('button').first();
}

/** Opens one of the household's app client IDs (an admin's rows on Connected accounts) and returns its form. */
async function clientIdForm(page: Page) {
  await page.getByTestId('client-ids').getByRole('button', { name: /^Microsoft/ }).click();
  return page.getByRole('form', { name: 'Microsoft client ID' });
}

/** Jelle's view of Mila's Outlook connection: Storage, her row, then the connection's row. */
async function openMarasOutlookFromStorage(page: Page) {
  const rows = page.getByRole('region', { name: 'Where everything lives' });
  await rows.getByRole('button', { name: 'Mila', exact: true }).click();
  await rows.getByRole('button', { name: /^Mila · Outlook/ }).click();
}

/** Starts Microsoft's device code from Mila's Connectors page, holds the fake's auto-approval, and returns once the code shows. */
async function startMicrosoft(page: Page, request: APIRequestContext, contacts: 'Keep a copy' | 'Move into Harbour') {
  await fake(request, 'microsoft', 'hold');
  await page.goto('/settings/connectors');
  await connectRow(page, 'Microsoft').click();
  const card = page.getByTestId('connect-microsoft');
  await expect(card).toBeVisible();
  await card.getByRole('radio', { name: contacts }).click();
  await card.getByRole('button', { name: 'Get a sign-in code' }).click();
  await expect(card.getByTestId('device-code')).toHaveAttribute('aria-label', /^Code [A-Z0-9 -]{6,}$/);
  await expect(card.getByRole('link', { name: /microsoft\.com\/devicelogin/ })).toBeVisible();
  await expect(card.getByText('Waiting for Microsoft')).toBeVisible();
  return card;
}

test('the admin sets the Microsoft client ID and it stays', async ({ page }) => {
  await openSignedIn(page, '/settings/connectors');
  let form = await clientIdForm(page);
  const field = form.getByLabel('Application (client) ID');
  await expect(field).toHaveValue(/^[0-9a-f-]{36}$/);
  const original = await field.inputValue();
  const next = '11111111-2222-4333-8444-555555555555';
  await field.fill(next);
  await form.getByRole('button', { name: 'Save Microsoft' }).click();
  await expect(page.getByTestId('client-ids').getByRole('button', { name: /^Microsoft/ })).toContainText('Set');
  await page.reload();
  form = await clientIdForm(page);
  await expect(form.getByLabel('Application (client) ID')).toHaveValue(next);
  // A malformed one is refused, and the field says so.
  await form.getByLabel('Application (client) ID').fill('not-a-guid');
  await form.getByRole('button', { name: 'Save Microsoft' }).click();
  await expect(form.getByLabel('Application (client) ID')).toHaveAttribute('aria-invalid', 'true');
  await form.getByLabel('Application (client) ID').fill(original);
  await form.getByRole('button', { name: 'Save Microsoft' }).click();
  await expect(form.getByLabel('Application (client) ID')).not.toHaveAttribute('aria-invalid', 'true');
  await page.reload();
  await expect((await clientIdForm(page)).getByLabel('Application (client) ID')).toHaveValue(original);
});

test('Mila connects Outlook: the code is shown, the fake approves, the calendar is copied and the contacts are moved', async ({ browser, request }) => {
  const page = await asMila(browser);
  const card = await startMicrosoft(page, request, 'Move into Harbour');
  await fake(request, 'microsoft', 'approve');
  await expect(card.getByTestId('connect-done')).toBeVisible({ timeout: 30_000 });
  await expect(page.getByTestId('connection')).toContainText('Outlook');

  await connectionRow(page).click();
  const panel = page.getByTestId('connected-account');
  await expect(panel).toBeVisible();
  // The contacts were moved into Harbour (the move runs as a job and ends with the permission turned off), the calendar is a copy.
  await expect(panel.getByText('Your contacts are in Harbour now')).toBeVisible({ timeout: 30_000 });
  await expect(panel.getByRole('radio', { name: 'Keep a copy' })).toHaveAttribute('aria-checked', 'true');
  await expect(panel.getByTestId('connection-state')).toHaveText('Up to date', { timeout: 30_000 });
  await expect(connectionRow(page)).toContainText('Up to date');

  // The owner's choices save at once and survive a reload.
  await panel.getByRole('radio', { name: 'Busy', exact: true }).click();
  await expect(panel.getByRole('radio', { name: 'Busy', exact: true })).toHaveAttribute('aria-checked', 'true');
  await page.reload();
  await connectionRow(page).click();
  await expect(page.getByTestId('connected-account').getByRole('radio', { name: 'Busy', exact: true })).toHaveAttribute('aria-checked', 'true');
  await page.getByTestId('connected-account').getByRole('radio', { name: 'Titles' }).click();

  // Jelle sees that it exists and how it is doing, and cannot change it.
  const jelle = await browser.newContext({ storageState: STORAGE_STATE, viewport: { width: 1440, height: 900 } });
  const jellePage = await jelle.newPage();
  await openSignedIn(jellePage, '/settings/storage');
  await openMarasOutlookFromStorage(jellePage);
  await expect(jellePage.getByText('Only Mila changes this connection.')).toBeVisible();
  await expect(jellePage.getByRole('radio', { name: 'Busy', exact: true })).toHaveCount(0);
  await jelle.close();
  await page.context().close();
});

test('a revoke at the fake turns the sync dot to error with the words, Reconnect is in Settings, and reconnecting clears it', async ({ browser, request }) => {
  const page = await asMila(browser);
  await openSignedIn(page, '/settings/people');
  const dot = page.getByTestId('sync-dot').first();
  await expect(dot).toHaveAttribute('data-state', /synced|syncing/);

  await fake(request, 'microsoft', 'revoke');
  const mine = (await connectorsOf(request, MILA)).find((c) => c.provider === 'microsoft');
  expect(mine).toBeTruthy();
  const sync = await request.post(`/api/connectors/${mine?.id}/sync`, { headers: await milaHeaders(request) });
  expect(sync.status()).toBe(202);
  await expect.poll(async () => (await connectorsOf(request, MILA)).find((c) => c.provider === 'microsoft')?.state, { timeout: 30_000 }).toBe('revoked');

  await expect(page.getByTestId('sync-dot').first()).toHaveAttribute('data-state', 'error', { timeout: 60_000 });
  await expect(page.getByTestId('sync-dot').first()).toHaveAttribute('aria-label', /needs you to sign in again/);

  // The problem dot opens that connection on Connected accounts, where Reconnect is.
  await page.getByTestId('sync-dot').first().click();
  await expect(page).toHaveURL(/\/settings\/connectors$/);
  await expect(connectionRow(page)).toContainText('needs you to sign in again');
  const panel = page.getByTestId('connected-account');
  await expect(panel.getByTestId('connection-state')).toContainText('needs you to sign in again');
  await page.getByTestId('reconnect-panel').getByRole('button', { name: 'Reconnect' }).click();

  await fake(request, 'microsoft', 'hold');
  await page.getByTestId('reconnect-panel').getByRole('button', { name: 'Reconnect with Microsoft' }).click();
  await expect(page.getByTestId('reconnect-panel').getByTestId('device-code')).toBeVisible();
  await fake(request, 'microsoft', 'approve');
  await expect(page.getByTestId('reconnect-panel').getByTestId('connect-done')).toBeVisible({ timeout: 30_000 });
  await expect(connectionRow(page)).toContainText(/Up to date|Checking…|Connecting…/, { timeout: 30_000 });
  await expect(page.getByTestId('sync-dot').first()).not.toHaveAttribute('data-state', 'error', { timeout: 30_000 });
  await page.context().close();
});

test('Disconnect keeps the copies, or deletes them', async ({ browser, request }) => {
  const page = await asMila(browser);
  await page.goto('/settings/connectors');
  const open = async () => {
    await connectionRow(page).click();
    return page.getByTestId('connected-account');
  };
  let panel = await open();
  await panel.getByRole('button', { name: 'Disconnect', exact: true }).click();
  await expect(panel.getByRole('group', { name: /Disconnect Outlook/ })).toContainText('copied');
  await panel.getByRole('button', { name: 'Disconnect and keep what is copied' }).click();
  await expect(page.getByTestId('connected-account')).toHaveCount(0);
  await expect(page.getByTestId('connection')).toHaveCount(0);
  const calendars = await request.get('/api/calendar/collections', { headers: await milaHeaders(request) });
  expect(calendars.ok()).toBe(true);
  const kept: unknown = await calendars.json();
  const keptRows: Array<{ id: string; name: string; source?: string }> = Array.isArray(kept) ? kept : [];
  const copies = keptRows.filter((c) => c.name === 'Calendar');
  expect(copies.length).toBeGreaterThan(0);
  // The copies stay as ordinary calendars of Mila's; this spec puts the seed back by deleting them.
  for (const copy of copies) expect((await request.delete(`/api/calendar/collections/${copy.id}`, { headers: await milaHeaders(request), data: { name: copy.name } })).status()).toBe(204);

  // Again, and this time the copies go.
  await fake(request, 'microsoft', 'up');
  const card = await startMicrosoft(page, request, 'Keep a copy');
  await fake(request, 'microsoft', 'approve');
  await expect(card.getByTestId('connect-done')).toBeVisible({ timeout: 30_000 });
  await page.goto('/settings/connectors');
  panel = await open();
  await panel.getByRole('button', { name: 'Disconnect', exact: true }).click();
  await panel.getByRole('button', { name: 'Disconnect and delete the copies' }).click();
  await expect(page.getByTestId('connected-account')).toHaveCount(0);
  expect((await connectorsOf(request, MILA)).filter((c) => c.provider === 'microsoft')).toHaveLength(0);
  await page.context().close();
});

test('iCloud connects with an app password and a wrong one says so', async ({ browser, request }) => {
  const page = await asMila(browser);
  await page.goto('/settings/connectors');
  await connectRow(page, 'iCloud').click();
  const card = page.getByTestId('connect-icloud');
  await card.getByLabel('Apple Account email').fill('mila@icloud.com');
  await card.getByLabel('App-specific password').fill('not a password');
  await card.getByRole('button', { name: 'Connect', exact: true }).click();
  // The refused password is marked where it is.
  await expect(card.getByLabel('App-specific password')).toHaveAttribute('aria-invalid', 'true');
  await expect(page.getByTestId('connection')).toHaveCount(0);

  await card.getByLabel('App-specific password').fill('abcd-efgh-ijkl-mnop');
  await card.getByRole('button', { name: 'Connect', exact: true }).click();
  await expect(card.getByTestId('connect-done')).toBeVisible({ timeout: 30_000 });
  await expect(page.getByTestId('connection')).toContainText('iCloud');
  await expect(card.getByLabel('App-specific password')).toHaveValue('');
  await cleanMila(request);
  await page.context().close();
});

test('a work feed is added, is up to date, and History says it was unchanged', async ({ browser, request }) => {
  const page = await asMila(browser);
  // The old address leads to Calendars, where the work feed is added from its row.
  await page.goto('/settings/work-feed');
  await expect(page).toHaveURL(/\/settings\/calendars$/);
  await page.getByRole('region', { name: 'Add' }).getByRole('button', { name: /^Work calendar/ }).click();
  await page.getByLabel('Calendar link').fill('http://not-https.example.org/x.ics');
  await page.getByRole('button', { name: 'Add the feed' }).click();
  await expect(page.getByLabel('Calendar link')).toHaveAttribute('aria-invalid', 'true');

  await page.getByLabel('Calendar link').fill(WORK_FEED);
  await page.getByRole('button', { name: 'Add the feed' }).click();
  const feed = page.getByTestId('work-feed');
  await expect(feed).toBeVisible();
  await expect(feed.getByTestId('feed-state')).toHaveText('Up to date');
  // The link is shown as the host and the last segment, never whole.
  await expect(feed.getByTestId('feed-link')).toContainText('outlook.office365.com');
  await expect(feed.getByTestId('feed-link')).toContainText('••••');
  await expect(feed.getByTestId('feed-link')).not.toContainText('fake0000');

  await feed.getByRole('radio', { name: '1 hour' }).click();
  await expect(feed.getByRole('radio', { name: '1 hour' })).toHaveAttribute('aria-checked', 'true');
  await feed.getByRole('button', { name: 'Check now' }).click();
  await feed.getByRole('tab', { name: 'History' }).click();
  await expect(feed.getByTestId('feed-history')).toContainText('Unchanged · 304', { timeout: 30_000 });

  // Who sees what: the same rows as for any calendar of yours.
  await feed.getByRole('tab', { name: 'Who sees what' }).click();
  await expect(feed.getByTestId('who-sees')).toBeVisible();
  await expect(feed.getByTestId('viewer-role:kid')).toBeVisible();

  await page.getByRole('button', { name: 'Remove this feed' }).click();
  await page.getByRole('group', { name: 'Remove this feed' }).getByRole('button', { name: 'Remove' }).click();
  await expect(page.getByTestId('work-feed-row')).toHaveCount(0);
  await page.context().close();
  expect((await connectorsOf(request, MILA)).filter((c) => c.provider === 'ics')).toHaveLength(0);
});

