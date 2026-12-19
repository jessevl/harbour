/**
 * @file speed.spec.ts
 * @description The speed budget rows for the shell, the calendar and Contacts, measured in Chromium against the seeded local server. Under the Vite dev server the page needs hundreds of module requests, which is most of the time to a first frame (about 2 s on Calendar), so the specs assert what the data layer owns hard (content within a frame, or 250 ms, of the page's own frame; no Loading words) and the absolute budgets only with SPEED_STRICT=1 (run it against a production build); both figures are always logged. The rows: a reload with the device filled shows content within 300 ms of navigation start; a screen seen before in the session shows its content in the first frame after the route renders and never shows "Loading" words; a screen with nothing in memory or on the device draws its frame within 100 ms of the click and its content within 300 ms. Mail has its own file (speed-mail.spec.ts); Settings › Care plan has its rows here, and so do the start of a device that knows nothing (the week is asked for beside the household, not after it) and the command palette (events from the device while the server has not answered): content in the frame of a revisit, from the device after a reload. Stepping to a week whose window is already on the device draws its events within two frames of its grid, and within 100 ms of the step under SPEED_STRICT=1 (measured here because jsdom cannot time a browser). A page-side MutationObserver stamps when each marker first exists, so the figures do not include Playwright's own round trips.
 */
import { expect, test, type Page } from '@playwright/test';
import { openMail } from './mail-open';
import { openSignedIn } from './test-config';

test.use({ viewport: { width: 1440, height: 900 } });

interface Marks {
  /** performance.now() of the last click, 0 before one. */
  t0: number;
  marks: Record<string, number>;
  /** "Loading ..." words seen anywhere on the page since the last click. */
  loading: string[];
}

/** The absolute budgets of the design are asserted only against a production build. */
const STRICT = process.env.SPEED_STRICT === '1';

const MARKERS: Record<string, string> = {
  calendar: '[data-testid="calendar"]',
  events: '[data-testid="event-block"]',
  contacts: '[data-testid="contacts"]',
  pending: '[data-testid="stage-pending"]',
  rows: '[data-testid="contact-list"] button',
  plan: '[data-testid="care-plan"]',
};

/** Installs the observer before any page script runs, so it also covers a reload. */
async function watchPage(page: Page): Promise<void> {
  await page.addInitScript((markers) => {
    const state = { t0: 0, marks: {} as Record<string, number>, loading: [] as string[] };
    (window as unknown as { __speed: typeof state }).__speed = state;
    document.addEventListener(
      'click',
      () => {
        state.t0 = performance.now();
        state.marks = {};
        state.loading = [];
      },
      true,
    );
    new MutationObserver(() => {
      const now = performance.now();
      for (const [name, selector] of Object.entries(markers)) if (!(name in state.marks) && document.querySelector(selector)) state.marks[name] = now;
      const words = /Loading (the |your )?[a-z ]+…/i.exec(document.body?.textContent ?? '');
      if (words && state.t0 > 0) state.loading.push(words[0]);
    }).observe(document, { childList: true, subtree: true, characterData: true });
  }, MARKERS);
}

async function read(page: Page): Promise<Marks> {
  return page.evaluate(() => (window as unknown as { __speed: Marks }).__speed);
}

async function openRail(page: Page, name: string): Promise<void> {
  const link = page.getByRole('navigation', { name: 'Sections' }).getByRole('link', { name, exact: true });
  await link.hover(); // intent: a hover warms the screen, as it does for a person
  await page.waitForTimeout(200);
  await link.click();
}

test.describe('reload with the device filled', () => {
  test('Calendar shows its events within 300 ms of navigation start', async ({ page }) => {
    await watchPage(page);
    await openSignedIn(page, '/calendar');
    await expect(page.getByTestId('event-block').first()).toBeVisible();
    await page.waitForTimeout(500); // the window reaches IndexedDB
    await page.reload();
    await expect(page.getByTestId('event-block').first()).toBeVisible();
    const { marks } = await read(page);
    console.log(`reload on Calendar: frame at ${Math.round(marks.calendar ?? -1)} ms, events at ${Math.round(marks.events ?? -1)} ms`);
    expect((marks.events ?? Infinity) - (marks.calendar ?? 0)).toBeLessThan(250);
    if (STRICT) expect(marks.events).toBeLessThan(300);
  });

  test('Contacts shows its list within 300 ms of navigation start', async ({ page }) => {
    await watchPage(page);
    await openSignedIn(page, '/contacts');
    await expect(page.getByTestId('contact-list').getByRole('button').first()).toBeVisible();
    await page.waitForTimeout(1000); // the cards reach IndexedDB
    await page.reload();
    await expect(page.getByTestId('contact-list').getByRole('button').first()).toBeVisible();
    const { marks } = await read(page);
    console.log(`reload on Contacts: frame at ${Math.round(marks.contacts ?? -1)} ms, rows at ${Math.round(marks.rows ?? -1)} ms`);
    expect((marks.rows ?? Infinity) - (marks.contacts ?? 0)).toBeLessThan(250);
    if (STRICT) expect(marks.rows).toBeLessThan(300);
  });
});

test.describe('Settings › Care plan', () => {
  test('the care plan shows within a frame of its own after a reload', async ({ page }) => {
    await watchPage(page);
    await openSignedIn(page, '/settings/care-plan');
    await expect(page.getByTestId('care-plan')).toBeVisible();
    await page.waitForTimeout(500); // the plan reaches IndexedDB
    await page.reload();
    await expect(page.getByTestId('care-plan')).toBeVisible();
    const { marks } = await read(page);
    console.log(`reload on the care plan: plan at ${Math.round(marks.plan ?? -1)} ms`);
    if (STRICT) expect(marks.plan).toBeLessThan(300);
  });

  test('the care plan comes back with its content in the first frame and no Loading words', async ({ page }) => {
    await watchPage(page);
    await openSignedIn(page, '/settings/care-plan');
    await expect(page.getByTestId('care-plan')).toBeVisible();
    await page.getByTestId('pane').getByRole('link', { name: 'People', exact: true }).click();
    await expect(page.getByTestId('people-settings')).toBeVisible();
    await page.getByTestId('pane').getByRole('link', { name: 'Care plan', exact: true }).click();
    await expect(page.getByTestId('care-plan')).toBeVisible();
    const care = await read(page);
    expect(care.loading).toEqual([]);
  });
});

test.describe('a screen seen before in this session', () => {
  test('Calendar comes back with its content in the first frame and no Loading words', async ({ page }) => {
    await watchPage(page);
    await openSignedIn(page, '/calendar');
    await expect(page.getByTestId('event-block').first()).toBeVisible();
    await openRail(page, 'Contacts');
    await expect(page.getByTestId('contact-list').getByRole('button').first()).toBeVisible();
    await openRail(page, 'Calendar');
    await expect(page.getByTestId('event-block').first()).toBeVisible();
    const seen = await read(page);
    expect(seen.marks.calendar).toBeDefined();
    // The frame and the events arrive in one commit (within a frame).
    expect((seen.marks.events ?? Infinity) - (seen.marks.calendar ?? 0)).toBeLessThanOrEqual(16);
    expect(seen.loading).toEqual([]);
  });

  test('Contacts comes back with its list in the first frame and no Loading words', async ({ page }) => {
    await watchPage(page);
    await openSignedIn(page, '/contacts');
    await expect(page.getByTestId('contact-list').getByRole('button').first()).toBeVisible();
    await openRail(page, 'Calendar');
    await expect(page.getByTestId('event-block').first()).toBeVisible();
    await openRail(page, 'Contacts');
    await expect(page.getByTestId('contact-list').getByRole('button').first()).toBeVisible();
    const seen = await read(page);
    expect((seen.marks.rows ?? Infinity) - (seen.marks.contacts ?? 0)).toBeLessThanOrEqual(16);
    expect(seen.loading).toEqual([]);
  });
});

test.describe('a screen with nothing in memory or on the device', () => {
  test('Contacts draws its frame within 100 ms of the click and its list within 300 ms', async ({ page }) => {
    await watchPage(page);
    await openSignedIn(page, '/calendar'); // a fresh browser context: no cards on the device yet
    await expect(page.getByTestId('event-block').first()).toBeVisible();
    await openRail(page, 'Contacts');
    await expect(page.getByTestId('contact-list').getByRole('button').first()).toBeVisible();
    const { t0, marks } = await read(page);
    const frame = Math.min(marks.contacts ?? Infinity, marks.pending ?? Infinity) - t0;
    const content = (marks.rows ?? Infinity) - t0;
    console.log(`first visit to Contacts: frame ${Math.round(frame)} ms, list ${Math.round(content)} ms after the click`);
    expect(content).toBeGreaterThan(0);
    if (STRICT) {
      expect(frame).toBeLessThan(100);
      expect(content).toBeLessThan(300);
    }
  });
});

test.describe('stepping a week', () => {
  test('the next week, cached on the device, shows its events within two frames of its grid and within 100 ms of the step', async ({ page }) => {
    await watchPage(page);
    await openSignedIn(page, '/calendar');
    await expect(page.getByTestId('event-block').first()).toBeVisible();
    const next = page.getByRole('button', { name: 'Next week' }).first();
    const back = page.getByRole('button', { name: 'Previous week' }).first();
    const firstDay = () => page.locator('div[data-day]').first().getAttribute('data-day');
    const thisWeek = await firstDay();
    // Forward once and back warm the next week's window; the second step forward is the measured one.
    await next.click();
    await expect.poll(firstDay).not.toBe(thisWeek);
    await expect(page.getByTestId('event-block').first()).toBeVisible();
    await page.waitForTimeout(500); // the window reaches IndexedDB
    await back.click();
    await expect.poll(firstDay).toBe(thisWeek);
    await page.evaluate((from) => {
      const w = window as unknown as { __step: { t0: number; grid: number; events: number } };
      w.__step = { t0: 0, grid: 0, events: 0 };
      addEventListener('click', () => { w.__step = { t0: performance.now(), grid: 0, events: 0 }; }, { capture: true, once: true });
      new MutationObserver(() => {
        const step = w.__step;
        if (step.t0 === 0) return;
        const now = performance.now();
        if (!step.grid && document.querySelector('div[data-day]')?.getAttribute('data-day') !== from) step.grid = now;
        if (step.grid && !step.events && document.querySelector('[data-testid="event-block"]')) step.events = now;
      }).observe(document, { childList: true, subtree: true, attributes: true });
    }, thisWeek);
    await next.click();
    await expect.poll(() => page.evaluate(() => (window as unknown as { __step: { events: number } }).__step.events)).toBeGreaterThan(0);
    const { t0, grid, events } = await page.evaluate(() => (window as unknown as { __step: { t0: number; grid: number; events: number } }).__step);
    const blocks = await page.getByTestId('event-block').count();
    console.log(`week step: grid ${Math.round(grid - t0)} ms, events ${Math.round(events - t0)} ms after the step (${blocks} event blocks in the seeded week)`);
    expect(events - grid).toBeLessThanOrEqual(32);
    if (STRICT) expect(events - t0).toBeLessThan(100);
  });
});

test.describe('a device that knows nothing yet', () => {
  test('asks for the week while the household has not answered, not after it', async ({ page }) => {
    // Hold the household's answer: the week's request must be on the wire before it comes.
    let release: () => void = () => undefined;
    const held = new Promise<void>((resolve) => {
      release = resolve;
    });
    await page.route('**/api/household', async (route) => {
      await held;
      await route.continue();
    });
    const range = page.waitForRequest((r) => new URL(r.url()).pathname === '/api/calendar/range', { timeout: 15_000 });
    await page.goto('/calendar');
    const asked = await range.then(() => true, () => false);
    release();
    expect(asked).toBe(true);
    await expect(page.getByTestId('event-block').first()).toBeVisible();
  });
});

test.describe('the command palette', () => {
  test('answers an event from the device before the server has answered, and its first open is quick', async ({ page }) => {
    await openMail(page); // Mail first: the week of the seed is on the device after the calendar was shown
    await page.getByRole('link', { name: 'Calendar', exact: true }).first().click();
    await expect(page.getByTestId('event-block').first()).toBeVisible();
    await page.waitForTimeout(1500); // the window reaches IndexedDB, the palette's chunk loads at idle
    await page.route('**/api/calendar/search**', () => new Promise<void>(() => undefined));
    await page.route('**/api/mail/search**', () => new Promise<void>(() => undefined));
    await page.evaluate(() => {
      const w = window as unknown as { __open: number };
      w.__open = 0;
      addEventListener('keydown', () => { const t = performance.now(); const poll = () => { if (document.activeElement?.getAttribute('role') === 'combobox') w.__open = performance.now() - t; else requestAnimationFrame(poll); }; requestAnimationFrame(poll); }, { capture: true, once: true });
    });
    await page.keyboard.press('Control+k');
    const box = page.getByRole('combobox', { name: /Search mail, events and contacts/ });
    await expect(box).toBeFocused();
    const opened = await page.evaluate(() => (window as unknown as { __open: number }).__open);
    console.log(`palette first open: ${Math.round(opened)} ms`);
    if (STRICT) expect(opened).toBeLessThan(50);
    await box.pressSequentially('deep work');
    // The server's searches never answer here: the row is the device's (an event of the week on screen, which is in the cached window).
    await expect(page.getByRole('group', { name: 'Events' }).getByRole('option', { name: /Deep work/ }).first()).toBeVisible({ timeout: 5000 });
  });
});
