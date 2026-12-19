/**
 * @file calendar-helpers.ts
 * @description Steps the calendar specs share: open the seed's week, grow an event's card into the full sheet, switch the view, drag a new event out on a day and save it from the popover, read the colour the page paints for a hue, and make a name no other test uses.
 */
import { readFileSync } from 'node:fs';
import { expect, type APIRequestContext, type Locator, type Page } from '@playwright/test';
import { OWN_PORT, SEED_WEEK, seedWeekFor } from './ports';
import { adminToken, openSignedIn, pinClock } from './test-config';

/** Opens the calendar on the seed's week (the clock is pinned to the seed's Monday), with the Family band open unless `family` says collapsed. */
export async function openWeek(page: Page, theme: 'light' | 'dark' = 'light', family: 'open' | 'collapsed' = 'open'): Promise<void> {
  await page.addInitScript(
    ([value, band]) => {
      window.localStorage.setItem('harbour-settings', JSON.stringify({ state: { theme: value, density: 'comfortable' }, version: 1 }));
      // The Family band starts collapsed for a person; the specs that read the care and dinner rows open it first.
      // Only the first load: a reload keeps what the person chose.
      if (window.localStorage.getItem('harbour-calendar-prefs') === null) window.localStorage.setItem('harbour-calendar-prefs', JSON.stringify({ state: { familyOpen: band === 'open', secondZone: '' }, version: 1 }));
    },
    [theme, family] as const,
  );
  await openSignedIn(page, '/calendar');
  // The session token expires before the seed's Monday, so the clock is pinned after the app has loaded, then Today jumps to the week.
  await pinClock(page);
  await page.getByRole('button', { name: 'Today', exact: true }).first().click();
  await expect(page.getByTestId('status-line')).toHaveText(/^[1-9][0-9]* events/);
}

/** A day's column once the grid has settled (its height and its place on screen stop changing): the hour height is fitted and the 07:00 opening scroll is made to the window after the first paint, so a box read at once can be of the old size and a drag aimed by it lands hours away. */
export async function settledColumn(page: Page, day: string): Promise<{ x: number; y: number; width: number; height: number }> {
  return settledBox(page.locator(`div[data-day="${day}"]`), `the column of ${day}`);
}

/** The box of `target` once two reads 120 ms apart agree: a block's place right after it appears, or after the grid scrolled, can still move (the week's data arriving, the grid's scroll restored). */
export async function settledBox(target: Locator, what = 'the block'): Promise<{ x: number; y: number; width: number; height: number }> {
  let last = '';
  for (let i = 0; i < 40; i += 1) {
    const box = await target.boundingBox();
    const now = box ? `${Math.round(box.x)}:${Math.round(box.width)}:${Math.round(box.height)}:${Math.round(box.y)}` : '';
    if (box && now === last) return box;
    last = now;
    await target.page().waitForTimeout(120);
  }
  throw new Error(`${what} is not on screen`);
}

/** Drags a slot on a day of the week and saves a new event from the popover; `people` are the names to pick under For. */
export async function dragNewEvent(page: Page, day: string, from: number, to: number, title: string, people: string[] = []): Promise<void> {
  let box: { x: number; y: number; width: number; height: number } | null = await settledColumn(page, day);
  // The all-day row sticks over the first hours: scroll the start out from under it. (The Family band sticks at the foot, below the hours.)
  const header = await page.getByRole('group', { name: 'All day', exact: true }).boundingBox();
  const under = header ? header.y + header.height + 10 - (box.y + from * (box.height / 24)) : 0;
  if (header && under > 0) {
    const before = box.y;
    await page.mouse.move(box.x + box.width / 2, header.y + header.height + 100);
    await page.mouse.wheel(0, -under);
    await expect.poll(async () => (await page.locator(`div[data-day="${day}"]`).boundingBox())?.y ?? before).toBeGreaterThan(before);
    box = await page.locator(`div[data-day="${day}"]`).boundingBox();
    if (!box) throw new Error(`the column of ${day} is not on screen`);
  }
  // The Family band sticks at the foot: scroll the end up from behind it.
  const foot = await page.getByRole('group', { name: 'Family', exact: true }).boundingBox();
  const over = foot ? box.y + to * (box.height / 24) + 10 - foot.y : 0;
  if (foot && over > 0) {
    const before = box.y;
    await page.mouse.move(box.x + box.width / 2, foot.y - 60);
    await page.mouse.wheel(0, over);
    await expect.poll(async () => (await page.locator(`div[data-day="${day}"]`).boundingBox())?.y ?? before).toBeLessThan(before);
    box = await page.locator(`div[data-day="${day}"]`).boundingBox();
    if (!box) throw new Error(`the column of ${day} is not on screen`);
  }
  const y = (hours: number) => box.y + hours * (box.height / 24);
  await page.mouse.move(box.x + box.width / 2, y(from));
  await page.mouse.down();
  await page.mouse.move(box.x + box.width / 2, y((from + to) / 2), { steps: 5 });
  await page.mouse.move(box.x + box.width / 2, y(to), { steps: 5 });
  await page.mouse.up();
  const popover = page.getByRole('dialog', { name: 'New event' });
  const field = popover.getByRole('textbox', { name: 'Title' });
  await field.fill(title);
  for (const name of people) await popover.getByRole('button', { name, exact: true }).click();
  await field.press('Enter');
  await expect(popover).toHaveCount(0);
}

/** The colour the page paints for a hue's fill. */
export const hueFill = (page: Page, hue: string) =>
  page.evaluate((name) => {
    const probe = document.createElement('div');
    probe.style.background = `var(--hue-${name}-fill)`;
    document.body.appendChild(probe);
    const colour = getComputedStyle(probe).backgroundColor;
    probe.remove();
    return colour;
  }, hue);

export const unique = (prefix: string) => `${prefix} ${Array.from({ length: 6 }, () => String.fromCharCode(97 + Math.floor(Math.random() * 26))).join('')}`;

/** A lane's cell of a day in Lanes: 0 is the week's Monday. */
export const laneCell = (page: Page, name: string, day: number) =>
  page.getByRole('row').filter({ has: page.getByRole('rowheader', { name, exact: true }) }).getByRole('cell').nth(day);

/** Opens Lanes on the seed's week. */
export async function openLanes(page: Page, theme: 'light' | 'dark' = 'light'): Promise<void> {
  await openWeek(page, theme);
  await chooseView(page, 'Lanes');
  await expect(page.getByRole('table', { name: 'Lanes' })).toBeVisible();
}

/** Opens a child's care day in the side panel from its care line in Lanes: Pip's Wednesday is `('Pip', 2, 'De Berkhof')`. */
export async function openCareDay(page: Page, child: string, day: number, band: string): Promise<void> {
  await laneCell(page, child, day).getByTestId('care-line').filter({ hasText: band }).click();
  await expect(page.getByTestId('care-panel')).toBeVisible();
}

/** Switches the calendar's view through the view menu in the bar. */
export async function chooseView(page: Page, name: 'Day' | 'Week' | 'Month' | 'Lanes' | 'Agenda'): Promise<void> {
  await page.getByRole('button', { name: /^View: / }).click();
  await page.getByRole('menuitemradio', { name }).click();
}

/** Grows the open event's card into the full sheet ("More options"): notes, reminders, the car, repeat and the zone are there, not in the card. */
export async function growCard(page: Page): Promise<void> {
  await page.getByTestId('event-card').getByRole('button', { name: /^More options/ }).click();
  await expect(page.getByTestId('side-panel')).toBeVisible();
}

// Read on first use: the file is written by the setup project, after Playwright has loaded this file to list its tests.
let seeded: Set<string> | null = null;
function seedWeek(): Set<string> {
  seeded ??= new Set(JSON.parse(readFileSync(seedWeekFor(OWN_PORT), 'utf8')) as string[]);
  return seeded;
}

async function weekObjects(request: APIRequestContext): Promise<Array<{ object: string; etag: string }>> {
  const headers = { Authorization: await adminToken(request) };
  const week: { instances: Array<{ object: string }> } = await (await request.get(SEED_WEEK, { headers })).json();
  const ids = [...new Set(week.instances.map((instance) => instance.object))];
  return Promise.all(ids.map(async (object) => ({ object, etag: ((await (await request.get(`/api/calendar/objects/${object}`, { headers })).json()) as { etag: string }).etag })));
}

/**
 * Puts the seed's week back as the fresh backend had it: every object the week did not have then (global.setup.ts noted them) is removed,
 * including anything an earlier spec on the same backend left behind. Specs that make events in the seed week call it after each test, so
 * a block they left never covers, crowds or adds to what a later spec reads (an event left at Wednesday 15:00 folds the next one there into "+1").
 */
export async function backToSeed(request: APIRequestContext): Promise<void> {
  const headers = { Authorization: await adminToken(request) };
  for (const { object, etag } of await weekObjects(request)) {
    if (seedWeek().has(object)) continue;
    await request.delete(`/api/calendar/events/${object}?notify=0`, { headers: { ...headers, 'If-Match': etag } });
  }
}
