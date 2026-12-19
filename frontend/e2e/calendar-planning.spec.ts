/**
 * @file calendar-planning.spec.ts
 * @description The calendar against the real seeded backend, signed in as Jelle, in the week after the seed's (Tuesday 17 November): free and busy while making an event (Mila's work meeting, made in a work calendar of hers, shows as busy, and Jelle's own Outlook feed too), a second event that needs the car at the same time says who else needs it in the new-event panel and in its event panel, and both blocks carry the clash mark; the origin line in the event panel for your calendar, the Family calendar, the Outlook work feed and a mail; the three kinds: Mila's work meeting is context, a gray block that does not open, and a pick-up nobody does yet is gray with "Who?". Everything made is removed again.
 */
import { expect, test, type APIRequestContext, type Page } from '@playwright/test';
import { growCard, openWeek, settledColumn, unique } from './calendar-helpers';
import { adminToken, TEST_USER, tokenFor } from './test-config';

test.describe.configure({ mode: 'serial' });
test.use({ viewport: { width: 1440, height: 1000 } });

const MILA = { email: 'mila@harbour.test', password: TEST_USER.password };
const TUESDAY = '2026-11-17';
const NEXT_WEEK = '/api/calendar/range?from=2026-11-16&to=2026-11-23&tz=Europe/Amsterdam';

let clinic: { id: string; name: string } | null = null;

/** Mila keeps a work calendar in Harbour with a meeting on Tuesday 10:00 to 11:00, which Jelle sees only as busy. */
test.beforeAll(async ({ request }) => {
  const headers = { Authorization: await tokenFor(request, MILA) };
  const name = unique('Clinic');
  const made = await request.post('/api/calendar/collections', { headers, data: { name, hue: 'green', work: true } });
  expect(made.status()).toBe(201);
  clinic = { id: ((await made.json()) as { id: string }).id, name };
  const meeting = await request.post('/api/calendar/events', {
    headers,
    data: { collection: clinic.id, event: { summary: 'Ward round', start: { dateTime: `${TUESDAY}T10:00:00`, tzid: 'Europe/Amsterdam' }, end: { dateTime: `${TUESDAY}T11:00:00`, tzid: 'Europe/Amsterdam' } } },
  });
  expect(meeting.status()).toBe(201);
});

/** Removes what the tests made in the week: Jelle's events, then Mila's work calendar with its meeting. */
async function cleanUp(request: APIRequestContext, titles: RegExp) {
  const headers = { Authorization: await adminToken(request) };
  const week: { instances: Array<{ object: string; summary: string }> } = await (await request.get(NEXT_WEEK, { headers })).json();
  for (const object of new Set(week.instances.filter((i) => titles.test(i.summary)).map((i) => i.object))) {
    const found = await request.get(`/api/calendar/objects/${object}`, { headers });
    if (found.ok()) await request.delete(`/api/calendar/events/${object}`, { headers: { ...headers, 'If-Match': ((await found.json()) as { etag: string }).etag } });
  }
}

// Each test puts its events away: a Planning event left on Tuesday 10:00 covers Jelle's Roadmap review for the test after it.
test.afterEach(async ({ request }) => {
  await cleanUp(request, /^(Planning|Garage) /);
});

test.afterAll(async ({ request }) => {
  if (clinic) await request.delete(`/api/calendar/collections/${clinic.id}`, { headers: { Authorization: await tokenFor(request, MILA) }, data: { name: clinic.name } });
});

async function openNextWeek(page: Page) {
  await openWeek(page);
  await page.getByRole('button', { name: 'Next week' }).first().click();
  await expect(page.locator(`div[data-day="${TUESDAY}"]`)).toBeVisible();
  // Mila's meeting is what the free-and-busy answers from: wait for the week's data before a slot is dragged.
  await expect(page.locator(`div[data-day="${TUESDAY}"] [data-kind="context"]`, { hasText: 'Busy' })).toBeVisible();
}

/** Drags a slot on Tuesday from `from` to `to` hours and returns the popover. */
async function dragSlot(page: Page, from: number, to: number) {
  // Read once the grid has settled: a box read while the 07:00 opening scroll is still to come puts the slot hours off.
  const box = await settledColumn(page, TUESDAY);
  const y = (hours: number) => box.y + hours * (box.height / 24);
  await page.mouse.move(box.x + box.width - 8, y(from));
  await page.mouse.down();
  await page.mouse.move(box.x + box.width - 8, y((from + to) / 2), { steps: 5 });
  await page.mouse.move(box.x + box.width - 8, y(to), { steps: 5 });
  await page.mouse.up();
  const popover = page.getByRole('dialog', { name: 'New event' });
  await expect(popover).toBeVisible();
  return popover;
}

test('making an event for Jelle and Mila on Tuesday shows Mila’s work meeting as busy, and a second car event then shows the clash and marks both', async ({ page }) => {
  await openNextWeek(page);
  const first = unique('Planning');
  const popover = await dragSlot(page, 10, 11);
  await popover.getByRole('textbox', { name: 'Title' }).fill(first);
  await popover.getByRole('button', { name: 'Jelle', exact: true }).click();
  await popover.getByRole('button', { name: 'Mila', exact: true }).click();
  const busy = popover.getByRole('region', { name: 'Free and busy' });
  // Mila's work calendar says only that she is busy; Jelle's own Outlook feed has his roadmap review then.
  await expect(busy.locator('li', { hasText: 'Mila' }).getByTestId('busy-words')).toHaveText('Busy 10:00–11:00 · Busy');
  await expect(busy.locator('li', { hasText: 'Jelle' }).getByTestId('busy-words')).toContainText('Busy 10:00–11:00');

  // More options: the full panel, with Needs the car. Nobody else needs it yet.
  await popover.getByRole('button', { name: 'More options' }).click();
  const form = page.getByRole('form', { name: 'New event, all details' });
  // A new event is on my own calendar unless it is for someone else; the car is a Family matter.
  await form.getByRole('button', { name: 'Family', exact: true }).click();
  await form.getByRole('checkbox', { name: 'Needs the car' }).check();
  await expect(form.getByText('The car is free then.')).toBeVisible();
  await form.getByRole('button', { name: /^Create event/ }).click();
  const firstBlock = page.getByRole('group', { name: new RegExp(`^${first}, 10:00 to 11:00`) });
  await expect(firstBlock).toBeVisible();
  await expect(firstBlock.getByRole('img', { name: 'Needs the car' })).toBeVisible();

  // The second, 10:30 to 11:30 with the car: the panel says who else needs it before it is made.
  const second = unique('Garage');
  const again = await dragSlot(page, 13, 14);
  await again.getByRole('textbox', { name: 'Title' }).fill(second);
  await again.getByRole('button', { name: 'More options' }).click();
  await form.getByLabel('From').fill('10:30');
  await form.getByLabel('From').press('Tab');
  await form.getByLabel('To').fill('11:30');
  await form.getByLabel('To').press('Tab');
  await form.getByRole('button', { name: 'Family', exact: true }).click();
  await form.getByRole('checkbox', { name: 'Needs the car' }).check();
  await expect(form.getByTestId('car-clash-note')).toHaveText('Jelle and Mila also need the car 10:00–11:00');
  await form.getByRole('button', { name: /^Create event/ }).click();

  // Both blocks carry the clash mark; nothing was blocked.
  const secondBlock = page.getByRole('group', { name: new RegExp(`^${second}, 10:30 to 11:30`) });
  for (const block of [firstBlock, secondBlock]) await expect(block.getByRole('img', { name: 'Needs the car, and so does another event then' })).toBeVisible();
  // Its panel says so too.
  await secondBlock.getByRole('button', { name: second }).click();
  await growCard(page);
  await expect(page.getByTestId('event-panel').getByTestId('car-clash-note')).toHaveText('Jelle and Mila also need the car 10:00–11:00');
});

test('every event panel says where the event came from, in the same place', async ({ page }) => {
  await openWeek(page);
  // Jelle's work calendar is the Outlook feed: read-only. The pane floats while a panel is open in a window under 1600 px, so the switch comes first.
  await page.getByTestId('calendar-pane').getByRole('checkbox', { name: /^Work/ }).check();
  const panel = page.getByTestId('event-panel');
  const open = async (name: RegExp, title: string) => {
    // The card of the one before may sit over this block.
    await page.keyboard.press('Escape');
    await page.getByRole('group', { name }).first().getByRole('button', { name: title }).click();
    return panel.getByTestId('origin-line');
  };
  await expect(await open(/^Deep work, 09:00 to 12:00/, 'Deep work')).toHaveText('Your calendar');
  await expect(await open(/^Football, 16:45 to 18:15/, 'Football')).toHaveText('Family calendar');
  // Sports day was made from the school's letter; Jelle reads that mail, so the line links to it.
  await expect(await open(/^Sports day, /, 'Sports day')).toHaveText(/^From a mail/);

  // Jelle's work calendar is the Outlook feed: read-only.
  await page.getByRole('button', { name: 'Next week' }).first().click();
  await expect(await open(/^Roadmap review, /, 'Roadmap review')).toHaveText('Outlook (work) · read-only');
});

test('Mila’s work meeting is context that cannot be opened, and a pick-up nobody does yet is a hatched bar', async ({ page }) => {
  await openNextWeek(page);
  const pane = page.getByTestId('calendar-pane');
  await pane.getByRole('checkbox', { name: /^Work/ }).check();
  const meeting = page.locator(`div[data-day="${TUESDAY}"] [data-kind="context"]`, { hasText: 'Busy' });
  await expect(meeting).toBeVisible();
  await expect(meeting.getByRole('button')).toHaveCount(0);
  await meeting.dispatchEvent('click');
  await expect(page.getByTestId('event-panel')).toHaveCount(0);

  // The care plan's pick-ups that nobody does yet are hatched bars that say "nobody yet" (care has no toggle).
  await page.getByRole('button', { name: 'Previous week' }).first().click();
  const open = page.locator('[data-testid^="handoff-"][data-open]').first();
  await expect(open).toBeVisible();
  await expect(open).toHaveAttribute('aria-label', /nobody yet/);
  await pane.getByRole('checkbox', { name: /^Work/ }).uncheck();
});

test('Find a time in the new-event panel lists the free stretches of the people it is for, and choosing one sets the time', async ({ page }) => {
  await openNextWeek(page);
  const popover = await dragSlot(page, 10, 11);
  await popover.getByRole('textbox', { name: 'Title' }).fill(unique('Planning'));
  await popover.getByRole('button', { name: 'Jelle', exact: true }).click();
  await popover.getByRole('button', { name: 'Mila', exact: true }).click();
  await popover.getByRole('button', { name: 'More options' }).click();
  const form = page.getByRole('form', { name: 'New event, all details' });
  // Find a time sits in the form's own, collapsed "More options".
  await form.getByRole('button', { name: /^More options/ }).click();
  await form.getByRole('button', { name: 'Find a time' }).click();
  const free = form.getByRole('region', { name: 'Free times' });
  // Mila's ward round holds 10:00 to 11:00 back on Tuesday: no stretch covers it.
  const tuesday = free.locator(`div[data-day="${TUESDAY}"]`);
  await expect(tuesday).toBeVisible();
  await expect(tuesday.getByRole('button', { name: /10:00 to 11:00$/ })).toHaveCount(0);
  // Workdays only leaves the weekend out.
  await form.getByRole('switch', { name: 'Workdays only' }).click();
  await expect(free.locator('div[data-day="2026-11-21"]')).toHaveCount(0);
  const first = tuesday.getByTestId('free-slot').first();
  const start = ((await first.textContent()) ?? '').slice(0, 5);
  await first.click();
  await expect(form.getByLabel('From')).toHaveValue(start);
  await form.getByRole('button', { name: 'Cancel' }).click();
});
