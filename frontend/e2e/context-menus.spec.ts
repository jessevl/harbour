/**
 * @file context-menus.spec.ts
 * @description The right-click menus against the real seeded backend, with the clock on the seed's Monday: a right click on a thread archives it and Undo brings it back (and the Menu key opens the same list); an event made for the spec has For toggled from its row of avatars, and the menu stays open for a second person, and is deleted from it with Undo, which brings it back; the open pick-up of Tim on Wednesday gets its Who from the menu's avatar row; a planned dinner's No cooking is ticked from its menu. Everything the specs change is put back, since the seed is shared with the other specs.
 */
import { expect, test, type APIRequestContext } from '@playwright/test';
import { openWeek, unique } from './calendar-helpers';
import { openMail, rowOf } from './mail-open';
import { listMeals, restoreMeals, setMeal } from './meal-helpers';
import { adminToken } from './test-config';

test.describe.configure({ mode: 'serial' });
test.use({ viewport: { width: 1440, height: 920 } });

const WEEK = '/api/calendar/range?from=2026-11-09&to=2026-11-16&tz=Europe/Amsterdam';

interface Seen {
  key: string;
  object: string;
  recurrenceId: string | null;
  summary: string;
  for?: string[];
  handoff?: string;
  collection: string;
}

async function week(request: APIRequestContext): Promise<Seen[]> {
  const body: { instances: Seen[] } = await (await request.get(WEEK, { headers: { Authorization: await adminToken(request) } })).json();
  return body.instances;
}

test('a right click on a thread archives it, Undo brings it back, and the Menu key opens the same menu', async ({ page }) => {
  await openMail(page);
  const row = rowOf(page, 'Idris turns 8!');
  await expect(row).toBeVisible();
  await row.click({ button: 'right' });
  const menu = page.getByRole('menu', { name: /Actions for Idris turns 8!/ });
  await expect(menu).toBeVisible();
  for (const name of [/^Open$/, /^Reply$/, /^Reply all$/, /^Forward$/, /^Archive$/, /^Make an event from this mail…$/, /^Spam$/, /^Delete$/]) await expect(menu.getByRole('menuitem', { name })).toBeVisible();
  await expect(menu.getByRole('menuitemradio', { name: 'Inbox' })).toHaveAttribute('aria-checked', /true|false/);
  await menu.getByRole('menuitem', { name: 'Archive', exact: true }).click();
  await expect(row).toHaveCount(0);
  await page.getByRole('button', { name: 'Undo' }).click();
  await expect(row).toBeVisible();

  // Shift+F10 on the focused row's link opens the menu, and Escape closes it and returns the focus.
  const link = row.getByRole('link').first();
  await link.focus();
  await page.keyboard.press('Shift+F10');
  await expect(page.getByRole('menu', { name: /Actions for Idris turns 8!/ })).toBeVisible();
  await page.keyboard.press('Escape');
  await expect(page.getByRole('menu')).toHaveCount(0);
  await expect(link).toBeFocused();
});

test('"Make an event from this mail…" opens the new event panel with the mail’s subject, and Create writes its source', async ({ page, request }) => {
  await openMail(page);
  await rowOf(page, 'Idris turns 8!').click({ button: 'right' });
  await page.getByRole('menuitem', { name: 'Make an event from this mail…' }).click();
  await expect(page).toHaveURL(/\/calendar/);
  const form = page.getByRole('form', { name: 'New event, all details' });
  await expect(form.getByLabel('Title')).toHaveValue('Idris turns 8!');
  const name = unique('FromMail');
  await form.getByLabel('Title').fill(name);
  await form.getByRole('button', { name: /Create event/ }).click();
  let made: Seen | undefined;
  await expect.poll(async () => (made = (await week(request).catch(() => [])).find((i) => i.summary === name))).toBeTruthy();
  const headers = { Authorization: await adminToken(request) };
  const object = await request.get(`/api/calendar/objects/${made?.object ?? ''}`, { headers });
  expect(object.ok()).toBe(true);
  expect(((await object.json()) as { master: { source?: string } }).master.source).toBeTruthy();
  await request.delete(`/api/calendar/events/${made?.object ?? ''}`, { headers: { ...headers, 'If-Match': ((await object.json()) as { etag: string }).etag } });
});

test('an event’s For is toggled from its avatar row, which keeps the menu open, and Delete has Undo', async ({ page, request }) => {
  const headers = { Authorization: await adminToken(request) };
  const home = (await week(request)).find((i) => i.summary === 'Deep work')?.collection;
  if (!home) throw new Error('Deep work is not in the seeded week');
  const name = unique('Menu');
  const created = await request.post('/api/calendar/events', {
    headers,
    data: { collection: home, event: { summary: name, start: { dateTime: '2026-11-14T15:00:00', tzid: 'Europe/Amsterdam' }, end: { dateTime: '2026-11-14T16:00:00', tzid: 'Europe/Amsterdam' } } },
  });
  expect(created.status()).toBe(201);
  await openWeek(page);
  const block = page.getByTestId('event-block').filter({ hasText: name });
  await block.click({ button: 'right' });
  const menu = page.getByRole('menu', { name: `Actions for ${name}` });
  await menu.getByRole('menuitemcheckbox', { name: 'Jelle' }).click();
  await expect(menu).toBeVisible();
  await expect(menu.getByRole('menuitemcheckbox', { name: 'Jelle' })).toHaveAttribute('aria-checked', 'true');
  await menu.getByRole('menuitemcheckbox', { name: 'Mila' }).click();
  await expect(menu.getByRole('menuitemcheckbox', { name: 'Mila' })).toHaveAttribute('aria-checked', 'true');
  await expect.poll(async () => (await week(request)).find((i) => i.summary === name)?.for?.length ?? 0).toBe(2);
  await page.keyboard.press('Escape');

  await block.click({ button: 'right' });
  await page.getByRole('menu', { name: `Actions for ${name}` }).getByRole('menuitem', { name: 'Delete' }).click();
  // No question: the toast's Undo brings the event back, and a second Delete takes it away for the clean-up.
  await expect(page.getByRole('dialog', { name: `Delete ${name}?` })).toHaveCount(0);
  await expect(block).toHaveCount(0);
  await expect.poll(async () => (await week(request)).some((i) => i.summary === name)).toBe(false);
  await page.getByRole('button', { name: 'Undo' }).click();
  await expect(block).toHaveCount(1);
  await expect.poll(async () => (await week(request)).some((i) => i.summary === name)).toBe(true);
  await block.click({ button: 'right' });
  await page.getByRole('menu', { name: `Actions for ${name}` }).getByRole('menuitem', { name: 'Delete' }).click();
  await expect.poll(async () => (await week(request)).some((i) => i.summary === name)).toBe(false);
});

test('the open pick-up gets its Who from its menu', async ({ page, request }) => {
  const headers = { Authorization: await adminToken(request) };
  const before = (await week(request)).find((i) => i.handoff === 'pick' && (i.for ?? []).length === 0);
  if (!before) throw new Error('the seed has no open pick-up');
  await openWeek(page);
  // A handoff is a slim marker in the grid; its right-click menu is the event's.
  const block = page.locator(`[data-testid="handoff-marker"][data-key="${before.key}"]`);
  await block.click({ button: 'right' });
  const menu = page.getByRole('menu', { name: /^Actions for / });
  await expect(menu.getByRole('menuitem', { name: 'Open the care day' })).toBeVisible();
  await menu.getByRole('menuitemradio', { name: 'Jelle' }).click();
  try {
    await expect.poll(async () => (await week(request)).find((i) => i.key === before.key)?.for?.length ?? 0).toBe(1);
  } finally {
    // Put the pick-up back to nobody.
    const now = (await week(request)).find((i) => i.key === before.key);
    if (now && (now.for ?? []).length > 0) {
      const undone = await request.patch(`/api/calendar/events/${before.object}`, {
        headers,
        data: { scope: 'occurrence', ...(before.recurrenceId ? { recurrenceId: before.recurrenceId } : {}), changes: { for: { from: now.for ?? [], to: [] } } },
      });
      expect(undone.status(), await undone.text()).toBe(200);
    }
  }
  await expect.poll(async () => (await week(request)).find((i) => i.key === before.key)?.for?.length ?? 0).toBe(0);
});

test('a planned dinner’s No cooking is ticked from its menu', async ({ page, request }) => {
  const kept = await listMeals(request);
  try {
    await setMeal(request, '2026-11-14', { date: '2026-11-14', dish: 'Soup', anyone: true });
    await openWeek(page);
    await page.getByRole('button', { name: 'Dinner Soup, change' }).click({ button: 'right' });
    const menu = page.getByRole('menu', { name: /Actions for dinner/ });
    await expect(menu.getByRole('menuitemcheckbox', { name: 'No cooking' })).toHaveAttribute('aria-checked', 'false');
    await menu.getByRole('menuitemcheckbox', { name: 'No cooking' }).click();
    await expect(menu.getByRole('menuitemcheckbox', { name: 'No cooking' })).toHaveAttribute('aria-checked', 'true');
    await expect.poll(async () => (await listMeals(request)).find((m) => m.date === '2026-11-14')?.noCooking).toBe(true);
  } finally {
    await restoreMeals(request, kept, ['2026-11-14']);
  }
});

test('Duplicate in an event’s menu copies it, opens the copy selected, and Undo removes the copy', async ({ page, request }) => {
  const headers = { Authorization: await adminToken(request) };
  const home = (await week(request)).find((i) => i.summary === 'Deep work')?.collection;
  if (!home) throw new Error('Deep work is not in the seeded week');
  const name = unique('Copy');
  const created = await request.post('/api/calendar/events', {
    headers,
    data: { collection: home, event: { summary: name, start: { dateTime: '2026-11-14T11:00:00', tzid: 'Europe/Amsterdam' }, end: { dateTime: '2026-11-14T12:00:00', tzid: 'Europe/Amsterdam' }, car: true } },
  });
  expect(created.status()).toBe(201);
  const original = ((await created.json()) as { object: { id: string } }).object.id;
  try {
    await openWeek(page);
    await page.getByTestId('event-block').filter({ hasText: name }).click({ button: 'right' });
    await page.getByRole('menu', { name: `Actions for ${name}` }).getByRole('menuitem', { name: 'Duplicate' }).click();
    await expect.poll(async () => (await week(request)).filter((i) => i.summary === name).length).toBe(2);
    await expect(page.getByTestId('event-panel').getByRole('textbox', { name: 'Title' })).toHaveValue(name);
    await page.getByRole('button', { name: 'Undo' }).click();
    await expect.poll(async () => (await week(request)).filter((i) => i.summary === name).length).toBe(1);
  } finally {
    const found = await request.get(`/api/calendar/objects/${original}`, { headers });
    if (found.ok()) await request.delete(`/api/calendar/events/${original}`, { headers: { ...headers, 'If-Match': ((await found.json()) as { etag: string }).etag } });
    for (const object of new Set((await week(request)).filter((i) => i.summary === name).map((i) => i.object))) {
      const copy = await request.get(`/api/calendar/objects/${object}`, { headers });
      if (copy.ok()) await request.delete(`/api/calendar/events/${object}`, { headers: { ...headers, 'If-Match': ((await copy.json()) as { etag: string }).etag } });
    }
  }
});
