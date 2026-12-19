/**
 * @file care-sick.spec.ts
 * @description The sick sheet against the real seeded backend: "Call in sick" on Pip's Wednesday (her daycare item in the calendar's Lanes) opens "Pip is ill today" as a sub-view of the calendar's side panel with Oma selected ("Free until 12:30"), Jelle and Mila with their meetings, the mail to De Berkhof and the move of the 17:45 pick-up. Ask Oma and tell De Berkhof prepares the mail (the draft when mail drafts are wired, else a mailto: link), and moves the 17:45 pick-up off Mila's day. The day is put back through the API afterwards; axe in both themes.
 */
import AxeBuilder from '@axe-core/playwright';
import { expect, test } from '@playwright/test';
import { clearOverrides, get } from './care-helpers';
import { laneCell, openCareDay, openLanes } from './calendar-helpers';

test.describe.configure({ mode: 'serial' });
test.use({ viewport: { width: 1440, height: 900 } });

interface DayAnswer {
  blocks: Array<{ child: string; kind: string; state: string | null; reason: string | null }>;
  handoffs: Array<{ time: string; kind: string; by: string | null; children: string[] }>;
}

test('Pip’s sick day prepares the mail to De Berkhof and moves the 17:45 pick-up', async ({ page, request }) => {
  await openLanes(page);
  try {
    await openCareDay(page, 'Pip', 2, 'De Berkhof');
    await page.getByTestId('care-panel').getByRole('button', { name: 'Call in sick' }).click();
    const sheet = page.getByTestId('side-panel');
    await expect(sheet).toContainText('Wednesday 11 November');
    await expect(sheet).toContainText('Daycare, full day · De Berkhof');
    const options = sheet.getByRole('radiogroup', { name: 'Who stays with Pip?' }).getByRole('radio');
    await expect(options).toHaveCount(3);
    await expect(options.nth(0)).toHaveAccessibleName(/^Oma\b.*Free until 12:30/);
    await expect(options.nth(0)).toBeChecked();
    await expect(options.nth(1)).toContainText('Jelle');
    await expect(options.nth(1)).toContainText('1 meeting: 13:45');
    await expect(options.nth(2)).toContainText('Mila');
    await expect(sheet.getByRole('switch', { name: 'Tell De Berkhof by mail' })).toBeChecked();
    await expect(sheet.getByRole('switch', { name: /^Move the 08:15 drop-off off Jelle.s day and the 17:45 pick-up off Mila.s day/ })).toBeChecked();
    await expect(sheet).toContainText('The mail is ready to read before it goes.');

    const posted = page.waitForResponse((r) => r.url().endsWith('/api/care/sick') && r.request().method() === 'POST');
    await sheet.getByRole('button', { name: 'Ask Oma and Opa and tell De Berkhof' }).click();
    const answer = (await (await posted).json()) as { draft?: string; mailto?: string; drafts: unknown[] };
    expect(answer.draft ?? answer.mailto ?? answer.drafts.length).toBeTruthy();

    const done = sheet.getByTestId('sick-done');
    await expect(done).toContainText('Pip’s day is in the week.');
    await expect(done).toContainText('The mail to De Berkhof is ready to read before it goes.');
    await expect(done.getByRole('link', { name: /^Open the (draft|mail)$/ })).toBeVisible();
    await done.getByRole('button', { name: 'Done' }).click();

    // The week shows Oma asked in place of daycare; the 17:45 pick-up is no longer Mila's.
    const day = await get<DayAnswer>(request, '/api/care/day?date=2026-11-11');
    const pip = day.blocks.filter((b) => b.reason === 'sick');
    expect(pip).toHaveLength(1);
    expect(pip[0]).toMatchObject({ kind: 'helper-ours', state: 'asked' });
    expect(day.handoffs.some((h) => h.time === '17:45' && h.kind === 'pick' && h.children.length > 0 && h.by !== null && h.children.includes(pip[0]?.child ?? ''))).toBe(false);
    await expect(laneCell(page, 'Pip', 2).getByTestId('care-line').filter({ hasText: /Oma at ours/ })).toBeVisible();
  } finally {
    await clearOverrides(request, '2026-11-11', ['sick']);
  }
  await page.reload();
  await openLanes(page);
  await expect(laneCell(page, 'Pip', 2).getByTestId('care-line').filter({ hasText: 'De Berkhof' })).toBeVisible();
});

for (const theme of ['light', 'dark'] as const) {
  test(`axe: the sick sheet, ${theme}`, async ({ page }) => {
    await openLanes(page, theme);
    await openCareDay(page, 'Pip', 2, 'De Berkhof');
    await page.getByTestId('care-panel').getByRole('button', { name: 'Call in sick' }).click();
    await expect(page.getByTestId('side-panel').getByRole('radio').first()).toBeVisible();
    await page.evaluate(() => document.fonts.ready);
    const results = await new AxeBuilder({ page }).analyze();
    const serious = results.violations.filter((v) => v.impact === 'serious' || v.impact === 'critical').map((v) => `${v.id}: ${v.nodes.map((n) => n.target.join(' ')).join('; ')}`);
    expect(serious).toEqual([]);
  });
}
