/**
 * @file calendar.spec.ts
 * @description The calendar on the seed's week (Monday 9 November 2026), signed in as Jelle, against the real backend with its seeded household. The clock is pinned to the seed's morning (after load, since the session token would not outlive it). Covered: the seed's typed line makes the event and shows its chips, a drag on the week opens the popover and Enter saves, Plan dinner adds a dish, the status line counts the seed week, axe is clean in both themes, and the server's own parse, ETag and 412 answers and the meals rules, called directly and from two browser contexts.
 */
import AxeBuilder from '@axe-core/playwright';
import { expect, test, type APIRequestContext } from '@playwright/test';
import { backToSeed, dragNewEvent, growCard, hueFill, openWeek, unique } from './calendar-helpers';
import { SEED_WEEK } from './ports';
import { adminToken, openSignedIn, pinClock, STORAGE_STATE } from './test-config';

test.use({ viewport: { width: 1440, height: 920 } });

const WEEK = SEED_WEEK;

// The seed's line, with Wednesday's football pick-up that has nobody.
const STATUS = '24 events6 of 7 dinners planned1 pick-up without a person';

// The queue reaches the server, so events a test makes would stay in the week the next test counts: each test starts from the seeded week exactly (calendar-helpers.ts backToSeed).
test.beforeEach(async ({ request }) => backToSeed(request));
test.afterEach(async ({ request }) => backToSeed(request));

test('the week shows its blocks, the status line counts them', async ({ page }) => {
  await openWeek(page);
  await expect(page.getByTestId('status-line')).toHaveText(STATUS);
  await expect(page.getByRole('group', { name: /^Deep work, 09:00 to 12:00/ })).toBeVisible();
  await expect(page.getByRole('button', { name: 'Plan dinner' })).toHaveCount(1);
  await expect(page.getByRole('group', { name: /^Football, 16:45 to 18:15/ })).toBeVisible();
});

test('section 1: the typed line makes the event and shows its chips', async ({ page }) => {
  await openWeek(page);
  await page.getByRole('button', { name: 'New event' }).first().click();
  await page.getByRole('textbox', { name: 'New event' }).fill('Football Tim every wed 16:45 to 18:15 at VV Parkland');
  const chips = page.getByRole('list', { name: 'What was understood' });
  await expect(chips.getByText('Tim')).toBeVisible();
  await expect(chips.getByText('Every Wednesday from 11 Nov')).toBeVisible();
  await expect(chips.getByText('16:45 to 18:15')).toBeVisible();
  await expect(chips.getByText('VV Parkland')).toBeVisible();
  await expect(chips.getByText('Your calendar')).toBeVisible();
  await page.keyboard.press('Enter');
  await expect(page.getByTestId('chip-entry')).toHaveCount(0);
  // The seed's own Football and the new one, side by side.
  await expect(page.getByRole('group', { name: /^Football, / })).toHaveCount(2);
  await expect(page.getByTestId('status-line')).toContainText('25 events');
});

test('section 2: dragging 16:45 to 18:15 opens the popover and Enter saves', async ({ page }) => {
  // The Family band is folded, as for a person who has not opened it: 18:15 is above it without a scroll.
  await openWeek(page, 'light', 'collapsed');
  const column = page.locator('div[data-day="2026-11-13"]');
  const box = await column.boundingBox();
  if (!box) throw new Error('the Friday column is not on screen');
  const y = (hours: number) => box.y + hours * (box.height / 24);
  await page.mouse.move(box.x + box.width / 2, y(16.75));
  await page.mouse.down();
  await page.mouse.move(box.x + box.width / 2, y(17.5), { steps: 5 });
  await page.mouse.move(box.x + box.width / 2, y(18.25), { steps: 5 });
  await page.mouse.up();
  const popover = page.getByRole('dialog', { name: 'New event' });
  await expect(popover).toBeVisible();
  await expect(popover.getByText('Fri 13 Nov')).toBeVisible();
  await expect(popover.getByRole('combobox', { name: 'From' })).toHaveValue('16:45');
  await expect(popover.getByRole('combobox', { name: 'To' })).toHaveValue('18:15');
  await popover.getByRole('textbox', { name: 'Title' }).fill('Choir');
  await page.keyboard.press('Enter');
  await expect(popover).toHaveCount(0);
  await expect(page.getByRole('group', { name: 'Choir, 16:45 to 18:15' })).toBeVisible();
});

test('Plan dinner adds a dish', async ({ page }) => {
  await openWeek(page);
  await page.getByRole('button', { name: 'Plan dinner' }).click();
  // The editor is in the side panel, under its heading in the bar.
  const panel = page.getByTestId('side-panel');
  await expect(page.getByRole('heading', { name: /^Dinner,/ })).toBeVisible();
  await panel.getByLabel('Dish').fill('Fish and chips');
  await panel.getByRole('button', { name: 'Save dinner' }).click();
  await expect(page.getByRole('group', { name: 'Dinner' }).getByRole('button', { name: 'Dinner Fish and chips, change' })).toBeVisible();
  await expect(page.getByRole('button', { name: 'Plan dinner' })).toHaveCount(0);
  await expect(page.getByTestId('status-line')).toContainText('7 of 7 dinners planned');
});

test('the People toggles filter the week and the status line follows', async ({ page }) => {
  await openWeek(page);
  await page.getByTestId('calendar-pane').getByRole('checkbox', { name: 'Nina' }).uncheck();
  // Nina's seven events go (two swims, drop-off, sports day, play date, paper round, swim bus).
  await expect(page.getByTestId('status-line')).toContainText('17 events');
});

for (const [theme, size] of [['light', 'desktop'], ['dark', 'desktop'], ['light', 'phone'], ['dark', 'phone']] as const) {
  test(`axe finds nothing serious on the calendar (${theme}, ${size})`, async ({ page }) => {
    if (size === 'phone') await page.setViewportSize({ width: 390, height: 844 });
    await openWeek(page, theme);
    await page.evaluate(() => document.fonts.ready);
    const results = await new AxeBuilder({ page }).analyze();
    const serious = results.violations.filter((v) => v.impact === 'serious' || v.impact === 'critical').map((v) => `${v.id}: ${v.nodes.map((n) => n.target.join(' ')).join('; ')}`);
    expect(serious).toEqual([]);
  });
}


const BOARD_NOW = '2026-11-09T07:42:00+01:00';

test('the server parses the typed line again and answers with the object and the next 62 days of instances', async ({ request }) => {
  const headers = { Authorization: await adminToken(request) };
  const created = await request.post('/api/calendar/events', { headers, data: { entry: { text: 'Choir every thu 19:00 to 20:00 at the church', now: BOARD_NOW } } });
  expect(created.status()).toBe(201);
  const body: { object: { id: string; master: { summary: string; rrule?: string; location?: string } }; instances: Array<{ object: string; start: string }> } = await created.json();
  expect(body.object.master.summary).toBe('Choir');
  expect(body.object.master.rrule).toContain('FREQ=WEEKLY');
  expect(body.object.master.location).toBe('the church');
  const mine = body.instances.filter((instance) => instance.object === body.object.id);
  expect(mine.length).toBeGreaterThanOrEqual(8);
  // The server parses with its own clock (it takes the device's moment only within five minutes of its own), so the first Thursday is the next one it knows.
  for (const instance of mine) expect(new Date(instance.start).getUTCDay() === 4 && instance.start.includes('T19:00:00')).toBe(true);
});

test('a typed line in the page ends up with the server’s id', async ({ page, request }) => {
  await openWeek(page);
  await page.getByRole('button', { name: 'New event' }).first().click();
  await page.getByRole('textbox', { name: 'New event' }).fill('Dentist Pip every fri 14:00 to 14:30');
  await page.keyboard.press('Enter');
  await expect(page.getByRole('group', { name: /^Dentist, 14:00 to 14:30/ })).toBeVisible();
  const headers = { Authorization: await adminToken(request) };
  await expect
    .poll(async () => {
      const week: { instances: Array<{ summary: string; object: string }> } = await (await request.get(WEEK, { headers })).json();
      return week.instances.some((instance) => instance.summary === 'Dentist' && !instance.object.startsWith('tmp'));
    })
    .toBe(true);
});

test('the range answers 304 to its own version and 400 to a window over 62 days', async ({ request }) => {
  const headers = { Authorization: await adminToken(request) };
  const first = await request.get(WEEK, { headers });
  expect(first.status()).toBe(200);
  const etag = first.headers().etag ?? '';
  expect(etag).toMatch(/^"[0-9a-f]+"$/);
  expect((await request.get(WEEK, { headers: { ...headers, 'If-None-Match': etag } })).status()).toBe(304);
  expect((await request.get('/api/calendar/range?from=2026-11-09&to=2027-02-09&tz=Europe/Amsterdam', { headers })).status()).toBe(400);
});

test('a change made elsewhere shows the conflict note, and a stale ETag gets a 412 with the object', async ({ browser, request }) => {
  const headers = { Authorization: await adminToken(request) };
  // The test makes its own event with a name no other test or run uses, so it never depends on seeded data that another
  // test (or an earlier run against the same server) may have changed.
  const week: { instances: Array<{ summary: string; collection: string }> } = await (await request.get(WEEK, { headers })).json();
  const home = week.instances.find((instance) => instance.summary === 'Deep work')?.collection;
  if (!home) throw new Error('Deep work is not in the seeded week');
  const name = unique('Conflict');
  const made = await request.post('/api/calendar/events', {
    headers,
    data: { collection: home, event: { summary: name, start: { dateTime: '2026-11-10T10:00:00', tzid: 'Europe/Amsterdam' }, end: { dateTime: '2026-11-10T11:00:00', tzid: 'Europe/Amsterdam' } } },
  });
  expect(made.status()).toBe(201);
  const target: { object: string } = { object: ((await made.json()) as { object: { id: string } }).object.id };

  const context = await browser.newContext({ storageState: STORAGE_STATE, viewport: { width: 1440, height: 920 } });
  // This window never hears realtime, so it cannot learn of the other client's rename before it edits: going offline
  // does not cut a realtime stream that is already open, and an echo that arrived first would rightly mean no conflict.
  await context.route('**/api/realtime**', (route) => route.abort());
  const other = await context.newPage();
  await openSignedIn(other, '/calendar');
  await pinClock(other);
  await other.getByRole('button', { name: 'Today', exact: true }).first().click();
  const block = other.getByRole('group', { name: new RegExp(`^${name}, 10:00 to 11:00`) });
  await expect(block).toBeVisible();
  // The all-day and Care rows stick over the first hours: bring the block to the middle, clear of them.
  await block.evaluate((el) => el.scrollIntoView({ block: 'center' }));
  await block.click();
  const title = other.getByRole('textbox', { name: 'Title' });
  await expect(title).toHaveValue(name);

  // This window goes offline and renames the event from the version it has; the other client renamed it meanwhile.
  await context.setOffline(true);
  const renamed = await request.patch(`/api/calendar/events/${target.object}`, { headers, data: { changes: { summary: { from: name, to: `${name} (moved)` } } } });
  expect(renamed.ok()).toBe(true);
  // Enter writes the waiting change at once; offline it is kept on this device.
  await title.fill(`${name} (mine)`);
  await title.press('Enter');
  await expect(other.getByRole('status').filter({ hasText: 'Saved on this device' })).toBeVisible();
  await context.setOffline(false);
  await expect(other.getByText('Someone changed the same thing a moment ago; yours was kept.')).toBeVisible({ timeout: 20_000 });
  await context.close();

  // A whole-object change with an old ETag is refused with the object as it is now.
  const object: { etag: string } = await (await request.get(`/api/calendar/objects/${target.object}`, { headers })).json();
  await request.patch(`/api/calendar/events/${target.object}`, { headers, data: { changes: { description: { from: null, to: 'Again' } } } });
  const refused = await request.delete(`/api/calendar/events/${target.object}`, { headers: { ...headers, 'If-Match': object.etag } });
  expect(refused.status()).toBe(412);
  const refusedBody: { data: { object: { id: string } } } = await refused.json();
  expect(refusedBody.data.object.id).toBe(target.object);
});

test('Plan dinner writes through the meals record API', async ({ request }) => {
  const jelle = { Authorization: await adminToken(request) };
  const dinner = { date: '2026-11-30', dish: 'Soup', verb: 'cooks', anyone: false, noCooking: false };
  const empty = await request.post('/api/collections/meals/records', { headers: jelle, data: { date: '2026-12-01' } });
  expect(empty.status()).toBe(400);
  expect(JSON.stringify(await empty.json())).toContain('dish');
  const made = await request.post('/api/collections/meals/records', { headers: jelle, data: dinner });
  expect(made.ok()).toBe(true);
  const id: string = (await made.json()).id;
  const later: { meals: Array<{ dish: string }> } = await (await request.get('/api/calendar/range?from=2026-11-30&to=2026-12-07&tz=Europe/Amsterdam', { headers: jelle })).json();
  expect(later.meals.map((meal) => meal.dish)).toContain('Soup');
  expect((await request.delete(`/api/collections/meals/records/${id}`, { headers: jelle })).status()).toBe(204);
});

test('Needs the car: ticked in the panel, the car icon is on the block after a reload', async ({ page, browser, request }) => {
  const headers = { Authorization: await adminToken(request) };
  const week: { instances: Array<{ summary: string; collection: string }> } = await (await request.get(WEEK, { headers })).json();
  // Needs the car is asked on the Family calendar (and where it is already set), so the event is made there.
  const home = week.instances.find((instance) => instance.summary === 'Football')?.collection;
  if (!home) throw new Error('Football is not in the seeded week');
  const name = unique('Car');
  const made = await request.post('/api/calendar/events', {
    headers,
    data: { collection: home, event: { summary: name, start: { dateTime: '2026-11-11T20:00:00', tzid: 'Europe/Amsterdam' }, end: { dateTime: '2026-11-11T21:00:00', tzid: 'Europe/Amsterdam' } } },
  });
  expect(made.status()).toBe(201);
  const id = ((await made.json()) as { object: { id: string } }).object.id;

  await openWeek(page);
  const block = page.getByRole('group', { name: new RegExp(`^${name}, 20:00 to 21:00`) });
  await expect(block).toBeVisible();
  await expect(block.getByRole('img', { name: 'Needs the car' })).toHaveCount(0);
  await block.getByRole('button', { name: name }).click();
  await growCard(page);
  await page.getByRole('checkbox', { name: 'Needs the car' }).check();
  await expect(block.getByRole('img', { name: 'Needs the car' })).toBeVisible();
  await expect
    .poll(async () => ((await (await request.get(`/api/calendar/objects/${id}`, { headers })).json()) as { master: { car?: boolean } }).master.car, { timeout: 20_000 })
    .toBe(true);

  // A fresh page (the session token cannot outlive the pinned clock of the first one) reads the week from the server.
  const context = await browser.newContext({ storageState: STORAGE_STATE, viewport: { width: 1440, height: 920 } });
  const again = await context.newPage();
  await openWeek(again);
  await expect(again.getByRole('group', { name: new RegExp(`^${name}, 20:00 to 21:00`) }).getByRole('img', { name: 'Needs the car' })).toBeVisible();
  await context.close();
  const stored: { etag: string } = await (await request.get(`/api/calendar/objects/${id}`, { headers })).json();
  expect((await request.delete(`/api/calendar/events/${id}`, { headers: { ...headers, 'If-Match': stored.etag } })).ok()).toBe(true);
});

test('an event for two people is gray with a dot for each of them', async ({ page }) => {
  await openWeek(page);
  const dentist = page.getByRole('group', { name: /^Dentist, 16:00 to 17:00, for \w+ and \w+$/ });
  await expect(dentist).toBeVisible();
  await expect(dentist.locator('[data-dot]')).toHaveCount(2);
  await expect(dentist).toHaveCSS('background-color', await page.evaluate(() => {
    const probe = document.createElement('div');
    probe.style.background = 'var(--hue-gray-fill)';
    document.body.appendChild(probe);
    const colour = getComputedStyle(probe).backgroundColor;
    probe.remove();
    return colour;
  }));
  // An event for one person shows no dots.
  await expect(page.getByRole('group', { name: /^Football, 16:45 to 18:15$/ }).locator('[data-dot]')).toHaveCount(0);
  // The seeded Gym needs the car.
  await expect(page.getByRole('group', { name: /^Gym, / }).getByRole('img', { name: 'Needs the car' })).toBeVisible();
});

/** True once the server has the event under its own id (the queue has sent the create). */
async function serverHas(request: APIRequestContext, summary: string): Promise<boolean> {
  const headers = { Authorization: await adminToken(request) };
  const week: { instances: Array<{ summary: string; object: string }> } = await (await request.get(WEEK, { headers })).json();
  return week.instances.some((instance) => instance.summary === summary && !instance.object.startsWith('tmp'));
}


test('a new event for nobody is on my own calendar and has my colour, before and after the server answers, without a reload', async ({ page, request }) => {
  await openWeek(page);
  const name = unique('Nobody');
  await dragNewEvent(page, '2026-11-14', 10, 11, name);
  const block = page.getByRole('group', { name: new RegExp(`^${name}, 10:00 to 11:00`) });
  // The seeded Deep work is mine: the same fill, and not the Family calendar's gray.
  const mine = await page.getByRole('group', { name: /^Deep work, / }).evaluate((element) => getComputedStyle(element).backgroundColor);
  expect(mine).not.toBe(await hueFill(page, 'gray'));
  await expect(block).toHaveCSS('background-color', mine);
  await expect.poll(() => serverHas(request, name)).toBe(true);
  // The page has the server's answer once the block is the server's object (no longer waiting).
  await expect(block).toHaveCount(1);
  await expect(block).toHaveCSS('background-color', mine);
  await expect(block).not.toHaveCSS('opacity', '0.7');
});

test('a new event for one person takes that person’s colour, before and after the server answers, without a reload', async ({ page, request }) => {
  await openWeek(page);
  const name = unique('Tim');
  await dragNewEvent(page, '2026-11-14', 12, 13, name, ['Tim']);
  const block = page.getByRole('group', { name: new RegExp(`^${name}, 12:00 to 13:00`) });
  const football = page.getByRole('group', { name: /^Football, 16:45 to 18:15$/ });
  const timFill = await football.evaluate((element) => getComputedStyle(element).backgroundColor);
  expect(timFill).not.toBe(await hueFill(page, 'gray'));
  await expect(block).toHaveCSS('background-color', timFill);
  await expect.poll(() => serverHas(request, name)).toBe(true);
  await expect(block).toHaveCount(1);
  await expect(block).toHaveCSS('background-color', timFill);
});

test('changing an event from one person to two in the panel makes it gray with two dots, without a reload', async ({ page, request }) => {
  await openWeek(page);
  const name = unique('Two');
  await dragNewEvent(page, '2026-11-14', 8, 9, name, ['Tim']);
  const block = page.getByRole('group', { name: new RegExp(`^${name}, 08:00 to 09:00`) });
  await expect.poll(() => serverHas(request, name)).toBe(true);
  await block.getByRole('button', { name }).click();
  // The card names who it is for on a line; pressing it opens the people to toggle.
  await page.getByTestId('event-panel').getByRole('button', { name: /^For: / }).click();
  await page.getByTestId('event-panel').getByRole('group', { name: 'For' }).getByRole('button', { name: 'Mila', exact: true }).click();
  const gray = await hueFill(page, 'gray');
  await expect(block).toHaveCSS('background-color', gray);
  await expect(block.locator('[data-dot]')).toHaveCount(2);
  // The server's answer to the patch replaces the preview; the block stays gray with its two dots.
  await expect
    .poll(async () => {
      const headers = { Authorization: await adminToken(request) };
      const week: { instances: Array<{ summary: string; hue: string; for: string[] }> } = await (await request.get(WEEK, { headers })).json();
      return week.instances.find((instance) => instance.summary === name)?.for.length;
    })
    .toBe(2);
  await expect(block).toHaveCSS('background-color', gray);
  await expect(block.locator('[data-dot]')).toHaveCount(2);
  await expect(block).not.toHaveCSS('opacity', '0.7');
});
