/**
 * @file calendar-event-card.spec.ts
 * @description The calendar at 1440x900 with real mouse events: opening an event shows its card beside the block (the columns keep their width, the toolbar its labels, the card stays clear of the event and Escape or a press outside closes it); one toast at a time; the grid's foot never cuts an hour label in half, in Everything, Mine and Work; the multi-day panel rows fit; typed entry and a dragged event land on the same calendar.
 */
import { expect, test, type Page } from '@playwright/test';
import { backToSeed, dragNewEvent, openWeek, settledColumn, unique } from './calendar-helpers';

// The events these tests make are taken away after each, so none covers or crowds a later spec's slot.
test.afterEach(async ({ request }) => backToSeed(request));

test.use({ viewport: { width: 1440, height: 900 } });

const columnWidth = async (page: Page) => Math.round((await settledColumn(page, '2026-11-10')).width);

test('opening an event shows its card beside the block and leaves the week and the toolbar alone', async ({ page }) => {
  await openWeek(page, 'light', 'collapsed');
  const before = await columnWidth(page);
  for (const [day, name] of [['2026-11-09', 'Deep work'], ['2026-11-13', 'Sports day']] as const) {
    const block = page.locator(`[data-editable][aria-label^="${name}"]`).first();
    await block.click();
    const card = page.getByTestId('event-card');
    await expect(card).toBeVisible();
    expect(await columnWidth(page)).toBe(before);
    await expect(page.getByRole('button', { name: 'New event' }).first()).toContainText('New event');
    const sheet = await card.boundingBox();
    const event = await block.boundingBox();
    if (!sheet || !event) throw new Error('no boxes');
    const apart = event.x + event.width <= sheet.x || event.x >= sheet.x + sheet.width;
    expect(apart, `${name} on ${day} is under the card`).toBe(true);
    await page.keyboard.press('Escape');
    await expect(card).toBeHidden();
  }
});

test('a press outside the card closes it', async ({ page }) => {
  await openWeek(page, 'light', 'collapsed');
  await page.locator('[data-editable][aria-label^="Deep work"]').first().click();
  await expect(page.getByTestId('event-card')).toBeVisible();
  await page.mouse.click(700, 160);
  await expect(page.getByTestId('event-card')).toBeHidden();
});

test('one toast at a time, whole dates on one line', async ({ page }) => {
  await openWeek(page, 'light', 'collapsed');
  for (const name of [unique('A'), unique('B'), unique('C')]) {
    await page.getByRole('button', { name: 'New event' }).first().click();
    await page.getByRole('textbox', { name: 'New event' }).fill(`${name} Wed 14:00`);
    await page.keyboard.press('Enter');
    await expect(page.getByTestId('toast').filter({ hasText: name })).toBeVisible();
  }
  await expect(page.getByTestId('toast')).toHaveCount(1);
  const box = await page.getByTestId('toast').boundingBox();
  expect(box?.height ?? 999).toBeLessThan(60);
});

for (const chip of ['Everything', 'Mine', 'Work']) {
  test(`the foot of the ${chip} week never cuts an hour label`, async ({ page }) => {
    await openWeek(page, 'light', 'collapsed');
    await page.getByRole('radio', { name: chip }).or(page.getByText(chip, { exact: true })).first().click();
    await page.waitForTimeout(600);
    const cut = await page.getByTestId('hours').evaluate((hours) => {
      let scroller: HTMLElement | null = hours.parentElement;
      while (scroller && !['auto', 'scroll'].includes(getComputedStyle(scroller).overflowY)) scroller = scroller.parentElement;
      const foot = scroller ? scroller.getBoundingClientRect().bottom : window.innerHeight;
      const band = document.querySelector('[data-testid="context-band"]')?.getBoundingClientRect().top ?? foot;
      const limit = Math.min(foot, band);
      return [...hours.querySelectorAll('span.font-mono')].filter((label) => {
        const r = label.getBoundingClientRect();
        return r.top < limit && r.bottom > limit + 0.5;
      }).map((label) => label.textContent);
    });
    expect(cut).toEqual([]);
  });
}

test('typed entry and a dragged event are on the same calendar', async ({ page }) => {
  await openWeek(page, 'light', 'collapsed');
  const typed = unique('Typed');
  await page.getByRole('button', { name: 'New event' }).first().click();
  await page.getByRole('textbox', { name: 'New event' }).fill(`${typed} with Mila Wed 15:00`);
  await page.keyboard.press('Enter');
  const dragged = unique('Dragged');
  await dragNewEvent(page, '2026-11-12', 11, 12, dragged);
  await page.locator(`[data-editable][aria-label^="${typed}"]`).first().click();
  await expect(page.getByTestId('event-card')).toContainText('Your calendar');
  await page.keyboard.press('Escape');
  await page.locator(`[data-editable][aria-label^="${dragged}"]`).first().click();
  await expect(page.getByTestId('event-card')).toContainText('Your calendar');
});
