/**
 * @file mail-open.ts
 * @description How the mail specs open Mail: the app loads on the calendar with the saved session, the clock is pinned to the seed's Monday (the session token expires before it, so only after the app has loaded), and Mail is opened by its link, so the lists group by that Monday. Updates opens from the Inbox's one Updates row. The rows' density is set where the person sets it, in Settings › Mail list (the list has no button for it). The seeded mail and its findings are read through the API as Jelle.
 */
import { expect, type Page } from '@playwright/test';
import { openSignedIn, pinClock } from './test-config';

export type Theme = 'light' | 'dark';

/** Opens Mail on the Inbox of All accounts with the clock on the seed's Monday (`pin: false` keeps the real clock, for what mail's own clock decides, such as snooze times). */
export async function openMail(page: Page, theme: Theme = 'light', { pin = true }: { pin?: boolean } = {}): Promise<void> {
  await page.addInitScript((value) => {
    window.localStorage.setItem('harbour-settings', JSON.stringify({ state: { theme: value, density: 'comfortable' }, version: 1 }));
  }, theme);
  await openSignedIn(page, '/calendar');
  if (pin) await pinClock(page);
  await page.getByRole('link', { name: 'Mail', exact: true }).first().click();
  await expect(page.getByTestId('thread-list')).toBeVisible();
  await expect(page.getByTestId('thread-row').first()).toBeVisible();
}

/** The list row of a thread by a word of its subject. */
export function rowOf(page: Page, subject: string | RegExp) {
  return page.getByTestId('thread-row').filter({ hasText: subject });
}

/** Opens Updates from the Inbox's Updates row and waits for its rows. */
export async function openUpdates(page: Page): Promise<void> {
  await page.getByTestId('updates-row').click();
  await expect(page).toHaveURL(/\/mail\/updates$/);
  await expect(page.getByRole('link', { name: 'Back to the Inbox' })).toBeVisible();
  await expect(page.getByTestId('thread-row').first()).toHaveAttribute('data-chip', 'updates');
}

/** Sets the rows' density in Settings › Mail list, the one place for it, and comes back to Mail. */
export async function setRowDensity(page: Page, density: 'Comfortable' | 'Compact'): Promise<void> {
  await page.getByRole('link', { name: 'Settings', exact: true }).first().click();
  await page.getByRole('link', { name: /^Mail list/ }).first().click();
  const card = page.getByTestId('mail-list-settings').getByRole('button', { name: density });
  await card.click();
  await expect(card).toHaveAttribute('aria-pressed', 'true');
  await page.getByRole('link', { name: 'Mail', exact: true }).first().click();
  await expect(page.getByTestId('thread-row').first()).toBeVisible();
}

/** Opens a thread from the list and waits for its subject. */
export async function openThread(page: Page, subject: string | RegExp): Promise<void> {
  await rowOf(page, subject).click();
  await expect(page.getByTestId('thread-pane')).toBeVisible();
  await expect(page.getByTestId('thread-subject')).toContainText(subject);
}

/** One finding of the open thread by a word of its title. */
export function finding(page: Page, text: string | RegExp) {
  return page.getByTestId('found').getByTestId('finding').filter({ hasText: text });
}

/** The quick actions of a mail row as the API takes them (docs/api/household.md). */
export interface QuickActionChoice {
  hover: string[];
  swipeRight: string | null;
  swipeLeft: string | null;
}

/** Sets Jelle's quick actions on the server (kept on the person, every device follows); null goes back to the defaults. Every spec of a worker shares its backend, so a spec that chooses puts the defaults back when it ends (`test.afterEach`). */
export async function setQuickActions(page: Page, choice: QuickActionChoice | null): Promise<void> {
  const status = await page.evaluate(async (quickActions) => {
    const auth = JSON.parse(window.localStorage.getItem('harbour-auth') ?? '{}') as { token?: string; record?: { id?: string } };
    const answer = await fetch(`/api/household/people/${auth.record?.id ?? ''}`, { method: 'PATCH', headers: { Authorization: auth.token ?? '', 'Content-Type': 'application/json' }, body: JSON.stringify({ quickActions }) });
    return answer.status;
  }, choice);
  expect(status).toBe(200);
}
