/**
 * @file calendar-feeds.spec.ts
 * @description Subscribing to a calendar from a link against the ICS fake: "Add a calendar from a link" in the calendar's pane opens the dialog, a bad link is refused in words, a good one for the Family is added and shows under Settings › Calendars as a row that says it is up to date and opens with the link masked (the old /settings/calendar-feeds address leads there), the same link twice is refused, a feed is renamed, and Remove asks first. Every feed is removed through the API at the end, since the seed is shared with the other specs.
 */
import { expect, test, type APIRequestContext } from '@playwright/test';
import { openSignedIn, tokenFor } from './test-config';

test.describe.configure({ mode: 'serial' });
test.use({ viewport: { width: 1440, height: 900 } });
test.setTimeout(120_000);

// The seed's own work feed (Jelle's "Work", which other specs rely on) is this address; a query makes this one another link that the fake serves the same.
const FEED = 'https://outlook.office365.com/owa/calendar/fake0000/calendar.ics?for=school';

/** Removes the feeds this spec made, whatever state a failed run left them in. The seed's Work feed stays: other specs need it. */
async function cleanFeeds(request: APIRequestContext) {
  const headers = { Authorization: await tokenFor(request) };
  const response = await request.get('/api/connectors', { headers });
  const body: unknown = await response.json();
  const rows: Array<{ id: string; provider: string; label: string }> = Array.isArray(body) ? body : [];
  for (const row of rows.filter((r) => r.provider === 'ics' && r.label !== 'Work')) await request.delete(`/api/connectors/${row.id}`, { headers, data: { keep: false } });
}

test.beforeAll(async ({ request }) => cleanFeeds(request));
test.afterAll(async ({ request }) => cleanFeeds(request));

test('a calendar from a link is added for the family, renamed and removed', async ({ page }) => {
  await openSignedIn(page, '/calendar');
  await page.getByTestId('calendar-pane').getByRole('button', { name: 'Add a calendar from a link' }).click();
  const dialog = page.getByRole('dialog', { name: 'Add a calendar from a link' });
  await expect(dialog).toBeVisible();

  await dialog.getByLabel('Calendar link').fill('http://not-https.example.org/x.ics');
  await dialog.getByRole('button', { name: 'Add the calendar' }).click();
  // A refused field is marked where it is, with its own sentence.
  await expect(dialog.getByLabel('Calendar link')).toHaveAttribute('aria-invalid', 'true');

  await dialog.getByLabel('Calendar link').fill(FEED.replace('https://', 'webcal://'));
  await dialog.getByLabel('Name').fill('School closed');
  await dialog.getByRole('radio', { name: 'Family' }).click();
  await dialog.getByRole('radio', { name: 'green' }).click();
  await dialog.getByRole('button', { name: 'Add the calendar' }).click();
  await expect(dialog).toBeHidden({ timeout: 30_000 });

  // The old address leads to Calendars, where the feed is a row that opens in place.
  await page.goto('/settings/calendar-feeds');
  await expect(page).toHaveURL(/\/settings\/calendars$/);
  const row = page.getByTestId('calendar-feed-row').filter({ hasText: 'School closed' });
  await expect(row).toContainText('Up to date');
  await row.getByRole('button').first().click();
  const feed = page.getByTestId('calendar-feed');
  await expect(feed).toBeVisible();
  await expect(feed.getByTestId('feed-state')).toHaveText('Up to date');
  await expect(feed.getByTestId('feed-link')).toContainText('outlook.office365.com');
  await expect(feed.getByTestId('feed-link')).not.toContainText('fake0000');

  // The same link twice is refused in words.
  await page.getByRole('region', { name: 'Add' }).getByRole('button', { name: /^From a link/ }).click();
  const again = page.getByRole('dialog', { name: 'Add a calendar from a link' });
  await again.getByLabel('Calendar link').fill(FEED);
  await again.getByRole('button', { name: 'Add the calendar' }).click();
  await expect(again.getByLabel('Calendar link')).toHaveAttribute('aria-invalid', 'true');
  await again.getByRole('button', { name: 'Cancel' }).click();

  await feed.getByRole('textbox', { name: 'Name' }).fill('School days off');
  await feed.getByRole('button', { name: 'Rename' }).click();
  await expect(page.getByTestId('calendar-feed-row').filter({ hasText: 'School days off' })).toBeVisible();

  await feed.getByRole('button', { name: 'Remove this feed' }).click();
  await feed.getByRole('group', { name: 'Remove this feed' }).getByRole('button', { name: 'Remove' }).click();
  await expect(page.getByTestId('calendar-feed')).toHaveCount(0);
});
