/**
 * @file shell.spec.ts
 * @description The shell, signed in as Jelle: the rail lists Mail, Calendar and Contacts in order, each section opens with its pane, the old Family address leads to the calendar, the settings gear leads to the settings pages in their groups, People lists the household (every adult the server holds, so specs that add one may run first), and the phone shows the three-tab bar (Mail, Calendar, People).
 */
import { expect, test, type APIRequestContext } from '@playwright/test';
import { adminToken, login, openSignedIn } from './test-config';

/** The names of the household's adults, as the server holds them. */
async function adultNames(request: APIRequestContext): Promise<string[]> {
  const household: unknown = await (await request.get('/api/household', { headers: { Authorization: await adminToken(request) } })).json();
  const people: unknown[] = typeof household === 'object' && household !== null && 'people' in household && Array.isArray(household.people) ? household.people : [];
  return people.flatMap((p) => (typeof p === 'object' && p !== null && 'role' in p && p.role === 'adult' && 'name' in p && typeof p.name === 'string' ? [p.name] : []));
}

test.describe('desktop shell', () => {
  test.use({ viewport: { width: 1440, height: 900 } });

  test('the index leads to the calendar and the rail has the three sections', async ({ page }) => {
    await openSignedIn(page, '/');
    await expect(page).toHaveURL(/\/calendar(\?(date|view)=[^&]*(&(date|view)=[^&]*)*)?$/);
    const links = page.getByRole('navigation', { name: 'Sections' }).getByRole('link');
    await expect(links).toHaveCount(3);
    for (const [i, name] of ['Mail', 'Calendar', 'Contacts'].entries()) await expect(links.nth(i)).toHaveAttribute('aria-label', name);
  });

  test('/mail opens the Inbox of All accounts with its pane', async ({ page }) => {
    await openSignedIn(page, '/mail');
    await expect(page.getByTestId('pane')).toBeVisible();
    await expect(page).toHaveURL(new RegExp('/mail/inbox$'));
    await expect(page.getByTestId('pane').getByRole('region', { name: 'All accounts' }).getByRole('link', { name: 'Inbox', exact: true })).toHaveAttribute('aria-current', 'page');
    await expect(page.getByTestId('thread-list')).toBeVisible();
  });

  test('/family leads to the calendar', async ({ page }) => {
    await openSignedIn(page, '/family');
    await expect(page).toHaveURL(/\/calendar/);
    await expect(page.getByRole('group', { name: 'Mini month' })).toBeVisible();
  });

  test('/calendar shows its pane with the mini month and People', async ({ page }) => {
    await openSignedIn(page, '/calendar');
    await expect(page.getByTestId('pane')).toBeVisible();
    await expect(page.getByRole('group', { name: 'Mini month' })).toBeVisible();
    await expect(page.getByRole('region', { name: 'People' })).toBeVisible();
  });

  test('the calendar pane lists the household with their names', async ({ page }) => {
    await openSignedIn(page, '/calendar');
    await expect(page.getByTestId('pane').getByText('Mila', { exact: true }).first()).toBeVisible();
  });

  test('the settings pages open from the pane', async ({ page }) => {
    await openSignedIn(page, '/calendar');
    await page.getByRole('link', { name: 'Settings', exact: true }).first().click();
    await expect(page.getByRole('heading', { level: 1, name: 'Profile' })).toBeVisible();
    for (const name of ['Keyboard', 'People', 'Care plan', 'Week and holidays', 'Mail accounts', 'Sign-in and security', 'Backups']) {
      await page.getByTestId('pane').getByRole('link', { name, exact: true }).click();
      await expect(page.getByRole('heading', { level: 1, name })).toBeVisible();
    }
  });

  test('People lists the household as rows that open in place', async ({ page, request }) => {
    // Specs that run earlier on the same backend may add adults (onboarding, first-load), so the rows are counted against the household the server holds now; the seed's two adults are among them.
    const adults = await adultNames(request);
    expect(adults).toEqual(expect.arrayContaining(['Jelle', 'Mila']));
    await openSignedIn(page, '/settings/people');
    const rows = page.getByRole('region', { name: 'Adults' }).getByTestId('person-row');
    await expect(rows).toHaveCount(adults.length);
    for (const name of ['Jelle', 'Mila']) await expect(rows.filter({ hasText: name }).first()).toBeVisible();
    await expect(page.getByRole('region', { name: 'Kids' }).getByRole('button', { name: 'Change Pip' })).toBeVisible();
    // People are listed in the order they were added, so the seed's Mila comes before any Mila a spec invited.
    await page.getByRole('button', { name: 'Change Mila' }).first().click();
    await expect(page.getByRole('form', { name: 'Change Mila' })).toBeVisible();
    // Mila signs in already, so there is nothing to invite her to.
    await expect(page.getByRole('button', { name: 'Invite Mila' })).toHaveCount(0);
    await expect(page.getByRole('button', { name: /^Add a person/ })).toBeVisible();
  });

  test('the side panel opens from the bar', async ({ page }) => {
    await openSignedIn(page, '/calendar');
    await page.getByRole('button', { name: 'Show side panel' }).click();
    await expect(page.getByTestId('side-panel')).toBeVisible();
  });

  for (const path of ['/mail', '/contacts', '/settings/people', '/settings/care-plan']) {
    test(`${path} has no side panel toggle`, async ({ page }) => {
      await openSignedIn(page, path);
      await expect(page.getByTestId('rail')).toBeVisible();
      await expect(page.getByRole('button', { name: /side panel/ })).toHaveCount(0);
    });
  }

  test('a server that does not answer shows the banner and the problem dot, and both go when it answers', async ({ page }) => {
    await openSignedIn(page, '/calendar');
    // The dot's own live region (sr-only) says the same words; the banner is the visible one.
    const banner = page.locator('[role=status]:not(.sr-only)').filter({ hasText: 'Harbour is not reachable' });
    await expect(banner).toHaveCount(0);
    await page.route('**/api/health', (r) => r.fulfill({ status: 503 }));
    // The browser coming back online asks the server at once; it answers 503.
    await page.evaluate(() => window.dispatchEvent(new Event('online')));
    await expect(banner).toBeVisible();
    await expect(page.getByTestId('sync-dot').first()).toHaveAttribute('data-state', 'error');
    await page.unroute('**/api/health');
    await page.evaluate(() => window.dispatchEvent(new Event('online')));
    await expect(banner).toHaveCount(0);
    await expect(page.getByTestId('sync-dot').first()).not.toHaveAttribute('data-state', 'error');
  });
});

test.describe('phone shell', () => {
  test.use({ viewport: { width: 390, height: 844 } });

  test('shows the large title and the four tabs round the create button, which adds what the page adds', async ({ page }) => {
    // People keeps the large title; the Calendar tab uses the compact one so the day starts higher.
    await openSignedIn(page, '/contacts');
    await expect(page.getByTestId('large-title')).toContainText('People');
    const bar = page.getByTestId('phone-tabs');
    const tabs = bar.getByRole('link');
    await expect(tabs).toHaveText(['Mail', 'Calendar', 'People', 'Settings']);
    await bar.getByRole('button', { name: 'New contact' }).click();
    await expect(page).toHaveURL(/\/contacts\/new$/);
    await tabs.nth(1).click();
    await bar.getByRole('button', { name: 'New event' }).click();
    await expect(page.getByRole('dialog', { name: 'New event' })).toBeVisible();
    await page.keyboard.press('Escape');
    await tabs.nth(3).click();
    await expect(page).toHaveURL(/\/settings/);
    // Settings adds nothing: the slot stays, empty, so the tabs do not move.
    await expect(bar.getByRole('button')).toHaveCount(0);
    await expect(bar.getByTestId('create-fab-empty')).toBeAttached();
  });
});

test.describe('signed out', () => {
  test.use({ storageState: { cookies: [], origins: [] } });

  test('the sign-in form signs Jelle in', async ({ page }) => {
    await login(page);
    await expect(page).toHaveURL(/\/calendar(\?(date|view)=[^&]*(&(date|view)=[^&]*)*)?$/);
  });
});
