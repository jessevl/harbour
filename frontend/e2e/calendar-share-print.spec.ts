/**
 * @file calendar-share-print.spec.ts
 * @description The calendar on the seed's week: the Calendars section (closed at first, remembered, a calendar off hides its events), the combined chip for care handoffs that meet, travel time on a new event (hatched lead-in, "Leave" words, kept after a reload), Share as a link (the address serves an .ics, revoking ends it), the printed week, and on the phone the View menu (Day, 3 days, Month, Year): the Year's day buttons of 44 px, the three days under the same header as the Day view (it stays while the hours scroll) and moved by a swipe that lands on a day, and the month's count of events without the care handoffs.
 */
import { expect, test, type Locator, type Page } from '@playwright/test';
import { dragNewEvent, openWeek } from './calendar-helpers';

test.use({ viewport: { width: 1440, height: 900 } });

/** A finger's sideways swipe as pointer events, paced over `ms` (a gesture's own timing), resting `rest` ms before it lifts. */
async function swipe(target: Locator, { from, y, by, ms, rest = 0 }: { from: number; y: number; by: number; ms: number; rest?: number }): Promise<void> {
  const at = (x: number) => ({ pointerId: 7, pointerType: 'touch', isPrimary: true, clientX: x, clientY: y });
  await target.dispatchEvent('pointerdown', at(from));
  const start = Date.now();
  for (let step = 1; step <= 6; step += 1) {
    while (Date.now() - start < (ms * step) / 6) await new Promise((resolve) => setTimeout(resolve, 4));
    await target.dispatchEvent('pointermove', at(from + (by * step) / 6));
  }
  if (rest > 0) await new Promise((resolve) => setTimeout(resolve, rest));
  await target.dispatchEvent('pointerup', at(from + by));
}

test('the Calendars section starts closed, opens, is remembered, and a calendar off hides its events', async ({ page }) => {
  await openWeek(page, 'light', 'collapsed');
  const section = page.getByRole('region', { name: 'Calendars' });
  await expect(section.getByRole('checkbox')).toHaveCount(0);
  await section.getByRole('button', { name: /^Calendars/ }).click();
  const boxes = section.getByRole('checkbox');
  expect(await boxes.count()).toBeGreaterThan(2);
  await expect.poll(() => page.evaluate(() => JSON.parse(window.localStorage.getItem('harbour-calendar-prefs') ?? '{}').state?.calendarsOpen)).toBe(true);
  const before = await page.getByTestId('event-block').count();
  await section.getByRole('checkbox', { name: /^Family \(family\)/ }).uncheck();
  await expect.poll(() => page.getByTestId('event-block').count()).toBeLessThan(before);
  await section.getByRole('checkbox', { name: /^Family \(family\)/ }).check();
  await expect.poll(() => page.getByTestId('event-block').count()).toBe(before);
});

test('care handoffs that meet are one marker with a list', async ({ page }) => {
  await openWeek(page, 'light', 'collapsed');
  const chips = page.getByTestId('handoff-group');
  await expect.poll(() => chips.count()).toBeGreaterThan(0);
  await expect(chips.first()).toHaveAttribute('aria-label', /Drop-offs|Pick-ups|Handoffs/);
  await chips.first().click();
  const list = page.getByRole('dialog', { name: /Drop-offs|Pick-ups|Handoffs/ });
  await expect(list.getByRole('button').first()).toBeVisible();
});

test('travel time on a new event draws a hatched lead-in and is kept', async ({ page }) => {
  await openWeek(page, 'light', 'collapsed');
  await dragNewEvent(page, '2026-11-12', 14, 15, 'Dentist trip');
  await page.getByText('Dentist trip').first().click();
  await page.getByRole('button', { name: /^More options/ }).click();
  await page.getByRole('combobox', { name: 'Travel time' }).click();
  await page.getByRole('option', { name: '45 min' }).click();
  await expect(page.getByTestId('leave-words')).toHaveText('Leave 13:15');
  await expect(page.getByTestId('travel-lead-in')).toHaveCount(1);
  await page.reload();
  await expect(page.getByTestId('travel-lead-in')).toHaveCount(1);
});

test('Share as a link serves an .ics and Revoke ends it', async ({ page, request }) => {
  await openWeek(page, 'light', 'collapsed');
  const section = page.getByRole('region', { name: 'Calendars' });
  await section.getByRole('button', { name: /^Calendars/ }).click();
  await section.getByRole('button', { name: /^Share .* as a link$/ }).first().click();
  const dialog = page.getByTestId('share-link-dialog');
  await dialog.getByRole('button', { name: 'Make the link' }).click();
  const url = await dialog.getByLabel(/^The link/).inputValue();
  expect(url).toMatch(/\/api\/feed\/.+\/calendar\.ics$/);
  const path = url.slice(url.indexOf('/api/feed/'));
  const served = await request.get(path);
  expect(served.status()).toBe(200);
  expect(await served.text()).toContain('BEGIN:VCALENDAR');
  await dialog.getByRole('button', { name: 'Revoke the link' }).click();
  await expect(dialog.getByLabel(/^The link/)).toHaveCount(0);
  expect((await request.get(path)).status()).toBe(404);
});

test('the print sheet holds the week, and nothing else prints', async ({ page }) => {
  await openWeek(page, 'light', 'collapsed');
  await page.evaluate(() => {
    window.print = () => undefined;
  });
  await page.getByRole('button', { name: /^View:/ }).click();
  await page.getByRole('menuitem', { name: 'Print the week' }).click();
  const sheet = page.getByTestId('print-sheet');
  await expect(sheet.getByTestId('print-day')).toHaveCount(7);
  await page.emulateMedia({ media: 'print' });
  await expect(sheet).toBeVisible();
  await expect(page.getByTestId('calendar-pane')).toBeHidden();
  await expect(sheet).toContainText('Football');
});

test.describe('on a phone', () => {
  test.use({ viewport: { width: 390, height: 844 } });
  const view = async (page: Page, name: 'Day' | '3 days' | 'Month' | 'Year') => {
    await page.getByRole('button', { name: /^View: / }).click();
    await page.getByRole('menuitemradio', { name, exact: true }).click();
    await expect(page.getByRole('button', { name: `View: ${name}` })).toBeVisible();
  };

  test('the Year\'s day buttons are at least 44 px', async ({ page }) => {
    await openWeek(page, 'light', 'collapsed');
    await view(page, 'Year');
    const cell = page.locator('[data-date="2026-11-10"]');
    await expect(cell).toBeVisible();
    const box = await cell.boundingBox();
    expect(box && box.width >= 44 && box.height >= 44).toBe(true);
  });
  test('the three days keep the Day view\'s header while the hours scroll, and a swipe lands on a day', async ({ page }) => {
    await openWeek(page, 'light', 'collapsed');
    const title = await page.getByTestId('calendar-period').getByRole('heading').textContent();
    await view(page, '3 days');
    const grid = page.getByTestId('three-day');
    await expect(grid).toBeVisible();
    const header = page.getByTestId('calendar-period');
    await expect(header.getByRole('heading')).toHaveText(title ?? '');
    for (const name of ['Previous 3 days', 'Today', 'Next 3 days']) await expect(header.getByRole('button', { name, exact: true })).toBeVisible();
    // The hours scroll under it: the header stays in view under the phone's bar.
    await page.locator('[data-stage-scroll]').first().evaluate((el) => el.scrollBy(0, 400));
    await expect.poll(async () => (await header.boundingBox())?.y ?? -1).toBeGreaterThanOrEqual(0);
    await expect(header.getByRole('button', { name: 'Next 3 days' })).toBeInViewport();
    // A slow swipe of 1.6 columns (the finger rests before it lifts) lands two days on, whole. A week waits either side.
    const days = grid.locator('[data-days-row]').first().getByRole('button', { name: /, open the day$/ });
    const first = await days.nth(7).textContent();
    const box = await grid.boundingBox();
    if (!box) throw new Error('no grid');
    const column = (box.width - 36) / 3;
    await swipe(grid, { from: box.x + box.width - 20, y: 600, by: -column * 1.6, ms: 480, rest: 150 });
    await expect.poll(() => days.nth(5).textContent()).toBe(first);
    await expect(grid).not.toHaveAttribute('data-settling');
    // A hard fling carries on by momentum: further than the finger went, and at most a week.
    const before = await days.nth(7).textContent();
    await swipe(grid, { from: box.x + box.width - 20, y: 600, by: -column * 1.6, ms: 90 });
    await expect.poll(() => days.nth(7).textContent()).not.toBe(before);
    await expect(grid).not.toHaveAttribute('data-settling');
    const moved = await days.evaluateAll((all, was) => all.findIndex((b) => b.textContent === was), before);
    // The day that was first is now `7 - moved` days back: more than the two the finger covered.
    expect(7 - moved).toBeGreaterThan(2);
    expect(7 - moved).toBeLessThanOrEqual(7);
  });

  test('the month counts each day\'s events, not its care handoffs', async ({ page }) => {
    await openWeek(page, 'light', 'collapsed');
    await view(page, 'Month');
    const month = page.getByRole('grid', { name: 'Month' });
    await expect(month).toBeVisible();
    // Monday of the seed's week has the stand-up and other events beside its drop-off and pick-up; its count leaves those two out.
    const monday = month.getByRole('button', { name: /^Monday 9 November/ });
    const label = (await monday.getAttribute('aria-label')) ?? '';
    const shown = Number(/, (\d+) events?,/.exec(label)?.[1] ?? '0');
    expect(shown).toBeGreaterThan(0);
    const handoffs = await page.evaluate(async () => {
      const token = (JSON.parse(localStorage.getItem('harbour-auth') ?? '{}') as { token?: string }).token ?? '';
      const answer = (await (await fetch('/api/calendar/range?from=2026-11-09&to=2026-11-10&tz=Europe/Amsterdam', { headers: { Authorization: token } })).json()) as { instances: Array<{ handoff?: string }> };
      return { all: answer.instances.length, handoffs: answer.instances.filter((i) => i.handoff).length };
    });
    expect(handoffs.handoffs).toBeGreaterThan(0);
    expect(shown).toBe(handoffs.all - handoffs.handoffs);
  });
});

test.describe('on a tablet', () => {
  test.use({ viewport: { width: 1180, height: 820 }, hasTouch: true });
  test('the week follows a finger to the next week and back; a mouse does not swipe it', async ({ page }) => {
    await openWeek(page, 'light', 'collapsed');
    const slide = page.getByTestId('week-slide');
    const hours = page.getByTestId('hours');
    const shown = () => hours.locator('[data-day]').first().getAttribute('data-day');
    const monday = await shown();
    const box = await hours.boundingBox();
    if (!box) throw new Error('no grid');
    // A slow drag past half the week lands on the next week; while it moves the weeks either side are laid out.
    await swipe(slide, { from: box.x + box.width * 0.8, y: 500, by: -box.width * 0.6, ms: 480, rest: 150 });
    await expect.poll(shown).not.toBe(monday);
    await expect(slide).not.toHaveAttribute('data-slide');
    await expect(hours.locator('[data-day]')).toHaveCount(7);
    const next = await shown();
    expect(Date.parse(next ?? '') - Date.parse(monday ?? '')).toBe(7 * 86_400_000);
    // A quick short flick goes back a week.
    await swipe(slide, { from: box.x + box.width * 0.3, y: 500, by: 90, ms: 80 });
    await expect.poll(shown).toBe(monday);
    // A mouse drag on the hours is a slot, never a swipe.
    await page.mouse.move(box.x + box.width * 0.8, 500);
    await page.mouse.down();
    await page.mouse.move(box.x + box.width * 0.3, 520, { steps: 6 });
    await expect(slide).not.toHaveAttribute('data-slide');
    await page.mouse.up();
    expect(await shown()).toBe(monday);
  });

  test('the Day view swipes a day at a time', async ({ page }) => {
    await openWeek(page, 'light', 'collapsed');
    await page.getByRole('button', { name: 'View: Week' }).click();
    await page.getByRole('menu', { name: 'View' }).getByRole('menuitemradio', { name: 'Day' }).click();
    const slide = page.getByTestId('week-slide');
    const hours = page.getByTestId('hours');
    await expect(hours.locator('[data-day]')).toHaveCount(1);
    const shown = () => hours.locator('[data-day]').first().getAttribute('data-day');
    const today = await shown();
    const box = await hours.boundingBox();
    if (!box) throw new Error('no grid');
    await swipe(slide, { from: box.x + box.width * 0.8, y: 500, by: -box.width * 0.6, ms: 480, rest: 150 });
    await expect.poll(shown).not.toBe(today);
    await expect(hours.locator('[data-day]')).toHaveCount(1);
    expect(Date.parse((await shown()) ?? '') - Date.parse(today ?? '')).toBe(86_400_000);
    await swipe(slide, { from: box.x + box.width * 0.3, y: 500, by: 90, ms: 80 });
    await expect.poll(shown).toBe(today);
  });
});
