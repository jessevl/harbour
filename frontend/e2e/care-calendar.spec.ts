/**
 * @file care-calendar.spec.ts
 * @description The care week in the calendar against the real seeded backend, on the seed's week of 9 November: in Lanes, each child's cell has one compact care line (the place per half day, a dot before for who drops off and one after for who picks up), never timed, the drop-offs and pick-ups are events in the adults' lanes, and the unassigned football pick-up is in the status line, whose press opens it; in Week the Care row sits under the all-day row with a line per child and "?" for the pick-up nobody does; a press on a line opens the care day in the side panel with Call in sick, the day's handoff events and "Change the usual week"; Swap this day moves Pip's Wednesday to Tuesday, replacing what was there, and says nothing of swap days (swaps are unlimited); lines follow the child's toggle and there is no Care toggle. Axe with the care day open, in both themes. Siblings share one drop-off event in Jelle's lane, whose panel has no scope choice and asks a helper.
 */
import AxeBuilder from '@axe-core/playwright';
import { expect, test } from '@playwright/test';
import { clearOverrides } from './care-helpers';
import { laneCell, openLanes, openWeek } from './calendar-helpers';

test.describe.configure({ mode: 'serial' });
test.use({ viewport: { width: 1440, height: 900 } });

const cell = laneCell;

test('Lanes shows the seed’s Monday: a care line per child, handoffs in the adults’ lanes, the open pick-up in the status line', async ({ page }) => {
  await openLanes(page);
  // Care as a button per place at the top of the child’s cell, stacked when the morning and the afternoon differ, never timed, with the dots of who drops off and picks up.
  await expect(cell(page, 'Nina', 0).getByTestId('care-line')).toHaveCount(2);
  await expect(cell(page, 'Nina', 0).getByTestId('care-line').first()).toContainText('De Rozenhoek');
  await expect(cell(page, 'Pip', 0).getByTestId('care-line')).toContainText('De Berkhof');
  await expect(cell(page, 'Pip', 0).getByTestId('care-line').locator('[data-dot="drop"]')).toHaveText('J');
  await expect(cell(page, 'Pip', 0).getByTestId('care-line').locator('[data-dot="pick"]')).toHaveText('M');
  await expect(cell(page, 'Tim', 2).getByTestId('care-line').last()).toContainText('At Oma’s');
  // The handoffs are ordinary events in the lane of the person who does them.
  await expect(cell(page, 'Jelle', 0).getByRole('button', { name: /Drop off Pip/ })).toBeVisible();
  await expect(cell(page, 'Mila', 0).getByRole('button', { name: /Pick up Pip/ })).toBeVisible();
  // There is no Care toggle; Pip's line follows Pip.
  await expect(page.getByTestId('calendar-pane').getByRole('checkbox', { name: /^Care/ })).toHaveCount(0);
  await page.getByTestId('calendar-pane').getByRole('checkbox', { name: 'Pip' }).uncheck();
  await expect(cell(page, 'Pip', 0).getByTestId('care-line')).toHaveCount(0);
  await page.getByTestId('calendar-pane').getByRole('checkbox', { name: 'Pip' }).check();

  // Wednesday's football pick-up has nobody: the status line says so, and a press opens it.
  const open = page.getByTestId('status-open-handoffs');
  await expect(open).toHaveText('1 pick-up without a person');
  await open.click();
  await expect(page.getByTestId('event-panel').getByTestId('origin-line')).toHaveText('From Tim’s care plan');
});

test('Week has a compact Care row per child pinned just above the Dinner row, with the place and the dots of who drops off and picks up', async ({ page }) => {
  await openWeek(page);
  const row = page.getByRole('group', { name: 'Care of Pip' });
  await expect(row).toBeVisible();
  await expect(row.getByText('Pip', { exact: true })).toBeVisible();
  await expect(page.getByRole('group', { name: 'Care', exact: true })).toHaveCount(0);
  await expect(page.getByRole('group', { name: 'All day', exact: true })).not.toContainText('Pip');
  // The rows sit right above Dinner, pinned with it under the hours wherever the day is scrolled to; each is one compact line.
  const dinner = page.getByRole('group', { name: 'Dinner' });
  for (const top of [0, 100000]) {
    await dinner.evaluate((el, y) => {
      let node = el.parentElement;
      while (node && getComputedStyle(node).overflowY !== 'auto') node = node.parentElement;
      node?.scrollTo({ top: y });
    }, top);
    const dinnerBox = await dinner.boundingBox();
    const lastBox = await page.getByRole('group', { name: /^Care of / }).last().boundingBox();
    expect(Math.abs((lastBox?.y ?? 0) + (lastBox?.height ?? 0) - (dinnerBox?.y ?? 0))).toBeLessThan(3);
  }
  expect((await row.getByTestId('care-line').first().boundingBox())?.height ?? 0).toBeLessThan(28);
  // Monday: Pip at De Berkhof, Jelle drops off, Mila picks up.
  const monday = row.getByTestId('care-line').first();
  await expect(monday).toContainText('De Berkhof');
  await expect(monday).toHaveAccessibleName(/^Pip: De Berkhof. Drop-off Jelle 08:15, pick-up Mila 17:45$/);
  await expect(monday.locator('[data-dot="drop"]')).toHaveText('J');
  await expect(monday.locator('[data-dot="pick"]')).toHaveText('M');
  // Wednesday: Tim's football pick-up has nobody.
  const tim = page.getByRole('group', { name: 'Care of Tim' }).getByRole('button', { name: /^Tim: .*pick-up: nobody yet$/ }).last();
  await expect(tim).toBeVisible();
  await expect(tim.locator('[data-dot="pick"]')).toHaveText('?');
  // A press opens the care day.
  await monday.click();
  await expect(page.getByTestId('care-panel')).toBeVisible();
});

test('a care line is not an event: a press opens the care day with Call in sick and its handoffs', async ({ page }) => {
  await openLanes(page);
  await cell(page, 'Pip', 2).getByTestId('care-line').click();
  const panel = page.getByTestId('care-panel');
  await expect(panel.getByRole('heading', { level: 2 })).toHaveText('Daycare, full day');
  await expect(panel).toContainText('Jelle 08:15');
  await expect(panel.getByRole('button', { name: 'Call in sick' })).toBeVisible();
  await expect(page.getByTestId('event-panel')).toHaveCount(0);
  const links = page.getByTestId('care-panel-links');
  await expect(links.getByRole('link', { name: 'Change the usual week' })).toHaveAttribute('href', '/settings/care-plan');
  await links.getByRole('button', { name: /^Drop off Pip · 08:15 · Jelle$/ }).click();
  await expect(page.getByTestId('origin-line')).toHaveText('From Pip’s care plan');
});

test('Swap this day opens in the calendar panel with Back to the care day', async ({ page }) => {
  await openLanes(page);
  await cell(page, 'Pip', 2).getByTestId('care-line').click();
  const panel = page.getByTestId('side-panel');
  await panel.getByRole('button', { name: 'Swap this day' }).click();
  // The sub-view's title is the panel header's (the docked bar keeps the page's own).
  await expect(page.getByRole('heading', { name: /^Swap / })).toBeVisible();
  await expect(panel.getByRole('list', { name: 'Days to swap to' })).toBeVisible();
  // No dialog of its own: the form is the panel's (the floating panel is itself the one overlay at this width).
  await expect(page.locator('[role="dialog"]:not([data-testid="side-panel-overlay"])')).toHaveCount(0);
  await expect(panel.getByTestId('care-panel')).toHaveCount(0);
  await page.getByRole('button', { name: 'Back', exact: true }).click();
  await expect(panel.getByTestId('care-panel')).toBeVisible();
  await panel.getByRole('button', { name: 'Call in sick' }).click();
  await expect(panel.getByTestId('sick-sheet')).toBeVisible();
  await page.getByRole('button', { name: 'Back', exact: true }).click();
  await expect(panel.getByTestId('care-panel')).toBeVisible();
});

test('Swap this day moves Pip’s Wednesday daycare to Tuesday, replacing what was there, with no count of swap days', async ({ page, request }) => {
  await openLanes(page);
  try {
    await cell(page, 'Pip', 2).getByTestId('care-line').click();
    const panel = page.getByTestId('side-panel');
    await panel.getByRole('button', { name: 'Swap this day' }).click();
    const days = panel.getByRole('list', { name: 'Days to swap to' });
    await expect(days).toBeVisible();
    await expect(panel).not.toContainText(/swap days?\b/i);
    await days.getByRole('button', { name: /^Tuesday/ }).click();
    await expect(panel.getByTestId('swap-clash')).toContainText('Swapping replaces it.');
    await panel.getByRole('button', { name: 'Replace and swap' }).click();
    await expect(cell(page, 'Pip', 1).getByTestId('care-line')).toHaveCount(1);
    await expect(cell(page, 'Pip', 1).getByTestId('care-line')).toContainText('De Berkhof');
    await expect(cell(page, 'Pip', 2).getByTestId('care-line')).toHaveCount(0);
  } finally {
    await clearOverrides(request, '2026-11-10', ['swap']);
  }
});

for (const theme of ['light', 'dark'] as const) {
  test(`axe: Lanes with a care day open, ${theme}`, async ({ page }) => {
    await openLanes(page, theme);
    await cell(page, 'Pip', 2).getByTestId('care-line').click();
    await expect(page.getByTestId('care-panel')).toContainText('Drop-off');
    await page.evaluate(() => document.fonts.ready);
    const results = await new AxeBuilder({ page }).analyze();
    const serious = results.violations.filter((v) => v.impact === 'serious' || v.impact === 'critical').map((v) => `${v.id}: ${v.nodes.map((n) => n.target.join(' ')).join('; ')}`);
    expect(serious).toEqual([]);
  });
}

test('siblings share one drop-off in Jelle’s lane; its panel changes that day and asks a helper', async ({ page }) => {
  await openLanes(page);
  const drop = cell(page, 'Jelle', 0).getByRole('button', { name: /Drop off Nina and Tim/ });
  await expect(drop).toHaveCount(1);
  await expect(cell(page, 'Jelle', 0).getByRole('button', { name: /Drop off (Nina|Tim)\b(?! and)/ })).toHaveCount(0);
  await drop.click();
  const panel = page.getByTestId('event-panel');
  await expect(panel.getByRole('group', { name: 'Changes apply to' })).toHaveCount(0);
  const who = panel.getByRole('group', { name: 'Who does it' });
  await expect(who.getByRole('button', { name: 'Jelle' })).toHaveAttribute('aria-pressed', 'true');
  await who.getByRole('button', { name: 'Ask Oma Rie' }).click();
  await expect(panel.getByTestId('handoff-asked')).toHaveText('Asked Oma Rie, waiting for an answer.');
});
