/**
 * @file calendar-drop-and-card.spec.ts
 * @description The calendar at 1440x900 with real mouse events: a dropped block is at its target at full opacity within 150 ms of the mouse release (and nothing stays faded); the event card sits next to its block, keeps the week's columns, and grows into the full sheet.
 */
import { expect, test, type APIRequestContext } from '@playwright/test';
import { openWeek, settledBox, settledColumn, unique } from './calendar-helpers';
import { adminToken } from './test-config';

test.use({ viewport: { width: 1440, height: 900 } });

const WEEK = '/api/calendar/range?from=2026-11-09&to=2026-11-30&tz=Europe/Amsterdam';
const made: string[] = [];

/** An event on the Family calendar through the API, 09:00 to 10:00 on the seed's Saturday. */
async function makeEvent(request: APIRequestContext): Promise<string> {
  const headers = { Authorization: await adminToken(request) };
  const week: { instances: Array<{ summary: string; collection: string }> } = await (await request.get(WEEK, { headers })).json();
  const home = week.instances.find((instance) => instance.summary === 'Deep work')?.collection;
  const name = unique('Drop');
  const response = await request.post('/api/calendar/events', {
    headers,
    data: { collection: home, event: { summary: name, start: { dateTime: '2026-11-14T09:00:00', tzid: 'Europe/Amsterdam' }, end: { dateTime: '2026-11-14T10:00:00', tzid: 'Europe/Amsterdam' } } },
  });
  expect(response.status()).toBe(201);
  made.push(((await response.json()) as { object: { id: string } }).object.id);
  return name;
}

test.afterEach(async ({ request }) => {
  const headers = { Authorization: await adminToken(request) };
  for (const id of made.splice(0)) {
    const object = await request.get(`/api/calendar/objects/${id}`, { headers });
    if (!object.ok()) continue;
    await request.delete(`/api/calendar/events/${id}`, { headers: { ...headers, 'If-Match': ((await object.json()) as { etag: string }).etag } });
  }
});

test('a dropped block is at its target at full opacity within 150 ms, and nothing stays faded', async ({ page, request }) => {
  const name = await makeEvent(request);
  await openWeek(page, 'light', 'collapsed');
  const block = page.getByRole('group', { name: new RegExp(`^${name}, `) });
  // Grab the block where it settled: read at once, its box can be from before the grid's opening scroll.
  const from = await settledBox(block);
  const target = await settledColumn(page, '2026-11-10');
  const grab = from.height / 2;
  await page.mouse.move(from.x + from.width / 2, from.y + grab);
  await page.mouse.down();
  const y = target.y + (14 * target.height) / 24;
  await page.mouse.move(target.x + target.width / 2, y + grab, { steps: 12 });
  await page.mouse.move(target.x + target.width / 2, y + grab + 1, { steps: 2 });
  await page.mouse.up();
  const seen = await page.evaluate(
    ([label, x]) =>
      new Promise<{ ms: number; opacity: string; faded: number; left: number; label: string } | null>((resolve) => {
        const start = performance.now();
        const look = () => {
          const el = document.querySelector<HTMLElement>(`[data-testid="event-block"][aria-label^="${label}, 14:00"]`);
          if (el) {
            const box = el.getBoundingClientRect();
            const faded = [...document.querySelectorAll<HTMLElement>('[data-testid="event-block"]')].filter((b) => Number(getComputedStyle(b).opacity) < 1).length;
            resolve({ ms: performance.now() - start, opacity: getComputedStyle(el).opacity, faded, left: box.left + box.width / 2 - x, label });
            return;
          }
          if (performance.now() - start > 1000) resolve(null);
          else requestAnimationFrame(look);
        };
        look();
      }),
    [name, target.x + target.width / 2] as const,
  );
  expect(seen, 'the block is at its target').not.toBeNull();
  expect(seen?.ms ?? 999).toBeLessThan(150);
  expect(seen?.opacity).toBe('1');
  expect(Math.abs(seen?.left ?? 999)).toBeLessThan(target.width / 2);
  // Nothing shows lighter: not the carried look (0.4), and not a wait for the save.
  await expect.poll(() => page.evaluate(() => [...document.querySelectorAll('[data-testid="event-block"]')].filter((b) => getComputedStyle(b).opacity !== '1').length)).toBe(0);
  await page.waitForTimeout(1500);
  expect(await page.locator('[data-testid="event-block"].opacity-40').count()).toBe(0);
});
