/**
 * @file add-care.spec.ts
 * @description Add care, opened from Settings › Care plan as a dialog, against the real seeded backend: Pip's spring-term pre-school on Tuesday and Thursday mornings. The grid shows what Pip's plan already holds (striped, not clickable) and the free halves; the live preview says "2 half days · 7 hours a week", "No clashes" and "Oma picks up both days · asked on save"; "Add to Pip's plan" saves the rules and asks Oma. The seed has no sign-up letter, so the form (a dialog; a sheet on a phone) is opened from the Plan's "Add care" button, empty; Mail's "Add care" on a sign-up finding calls the same opener with the letter's child, place and dates. What the spec saves is removed through the API; axe at 1440 and 375 px in both themes.
 */
import AxeBuilder from '@axe-core/playwright';
import { expect, test, type Page } from '@playwright/test';
import { expectFormClosed, formHost, get, send } from './care-helpers';
import { pickDay } from './picker-helpers';
import { openSignedIn } from './test-config';

test.describe.configure({ mode: 'serial' });
test.setTimeout(90_000);
test.use({ viewport: { width: 1440, height: 900 } });

interface Ask {
  id: string;
  kind: string;
  text: string;
  state: string;
}
interface Plan {
  rules: Array<{ series: string; child: string; kind: string; start: string }>;
}

async function pick(page: Page, label: string, option: string): Promise<void> {
  await formHost(page, 'Add care').getByRole('combobox', { name: label }).click();
  await page.getByRole('option', { name: option }).click();
}

async function openAddCare(page: Page) {
  await openSignedIn(page, '/settings/care-plan');
  await page.getByRole('button', { name: 'Add care' }).first().click();
  const dialog = formHost(page, 'Add care');
  await expect(dialog.getByTestId('add-care')).toBeVisible();
  return dialog;
}

test('adding Pip’s pre-school shows the clash-free preview and asks Oma on save', async ({ page, request }) => {
  const dialog = await openAddCare(page);
  try {
    // Pip and the pre-school group start chosen.
    await expect(dialog.getByRole('radio', { name: 'Pip' })).toBeChecked();
    await expect(dialog.getByRole('radio', { name: /^Pre-school/ })).toBeChecked();
    await expect(dialog.getByRole('combobox', { name: 'Where' })).toContainText('Pre-school group');
    await pickDay(page, dialog, 'First day', '2027-01-04');
    await pickDay(page, dialog, 'Last day (optional)', '2027-07-09');

    // What the plan holds is striped and not a button; the free mornings are.
    const grid = dialog.getByRole('group', { name: 'Which half days' });
    await expect(grid.getByRole('img', { name: 'Monday morning: Daycare, already planned' })).toBeVisible();
    await expect(grid.getByRole('img', { name: /^Tuesday afternoon: Oma at ours, already planned/ })).toBeVisible();
    await expect(grid.getByRole('button', { name: 'Monday morning' })).toHaveCount(0);
    await grid.getByRole('button', { name: 'Tuesday morning' }).click();
    await grid.getByRole('button', { name: 'Thursday morning' }).click();
    await expect(grid.getByRole('button', { name: 'Tuesday morning' })).toHaveAttribute('aria-pressed', 'true');

    // The drop-off is Mila's, as in the seed; Oma picks up at 12:00 because her afternoon follows.
    for (const day of ['Tuesday', 'Thursday']) await pick(page, `${day} drop-off by`, 'Mila');
    await expect(dialog.getByRole('combobox', { name: 'Tuesday pick-up by' })).toContainText('Oma Rie');
    await expect(dialog.getByLabel('Tuesday drop-off time')).toHaveValue('08:25');
    await expect(dialog.getByLabel('Tuesday pick-up time')).toHaveValue('12:00');

    const preview = dialog.getByTestId('care-preview');
    await expect(preview).toContainText('No clashes');
    await expect(preview).toContainText('Oma picks up both days');
    await expect(preview).toContainText('asked on save');
    await expect(dialog).toContainText('2 half days · 7 hours a week');
    await expect(dialog.getByRole('heading', { name: 'Pip’s week from January' })).toBeVisible();

    await dialog.getByRole('button', { name: 'Add to Pip’s plan' }).click();
    const done = dialog.getByTestId('add-care-done');
    await expect(done).toContainText('Added to Pip’s plan.');
    await expect(done).toContainText('Asked Oma.');
    await done.getByRole('button', { name: 'Done' }).click();
    await expectFormClosed(dialog);

    // Saving made the ask.
    const asks = await get<Ask[]>(request, '/api/care/asks?state=asked');
    const ask = asks.find((a) => a.kind === 'rule');
    // The article before the place name is optional.
    expect(ask?.text).toMatch(/^Can you pick up Pip from (the )?Pre-school group on Tuesdays and Thursdays at 12:00, from 4 January\?$/);
  } finally {
    const asks = await get<Ask[]>(request, '/api/care/asks?state=asked');
    for (const ask of asks.filter((a) => a.kind === 'rule')) await send(request, 'DELETE', `/api/care/asks/${ask.id}`).catch(() => undefined);
    const plan = await get<Plan>(request, '/api/care/plan?date=2027-01-04');
    const series = new Set(plan.rules.filter((r) => r.kind === 'pre' && r.start === '2027-01-04').map((r) => r.series));
    for (const id of series) await send(request, 'DELETE', `/api/care/series/${id}`).catch(() => undefined);
  }
});

for (const theme of ['light', 'dark'] as const) {
  for (const size of [{ label: '1440', width: 1440, height: 900 }, { label: '375', width: 375, height: 812 }] as const) {
    test(`axe: Add care at ${size.label} px, ${theme}`, async ({ page }) => {
      await page.addInitScript((value) => {
        window.localStorage.setItem('harbour-settings', JSON.stringify({ state: { theme: value, density: 'comfortable' }, version: 1 }));
      }, theme);
      await page.setViewportSize({ width: size.width, height: size.height });
      const dialog = await openAddCare(page);
      await pickDay(page, dialog, 'First day', '2027-01-04');
      await dialog.getByRole('group', { name: 'Which half days' }).getByRole('button', { name: 'Tuesday morning' }).click();
      await expect(dialog.getByTestId('care-preview')).toContainText('No clashes');
      await expect(dialog.getByRole('button', { name: /^Add to .* plan$/ })).toBeEnabled();
      await page.evaluate(() => document.fonts.ready);
      await page.waitForTimeout(500);
      const results = await new AxeBuilder({ page }).analyze();
      const serious = results.violations.filter((v) => v.impact === 'serious' || v.impact === 'critical').map((v) => `${v.id}: ${v.nodes.map((n) => n.target.join(' ') + ' ' + n.html.slice(0, 140)).join('; ')}`);
      expect(serious).toEqual([]);
    });
  }
}
