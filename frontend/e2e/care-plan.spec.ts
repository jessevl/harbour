/**
 * @file care-plan.spec.ts
 * @description The plan and the places at Settings › Care plan against the real seeded backend: the usual week of the three children, Oma and Opa's usual days and their next away stretch on the Family who help card, the four place cards with their hours and closed days; adding, changing and deleting a place through its form (a dialog, a sheet on a phone); adding away days on the Away card (far in the future, for the signed-in adult, removed again through the API); axe at 1440 and 375 px in light and dark. The changes this spec makes are undone, so other specs and the visual baselines see the seed.
 */
import AxeBuilder from '@axe-core/playwright';
import { expect, test } from '@playwright/test';
import { expectFormClosed, formHost } from './care-helpers';
import { pickDay, typeTime } from './picker-helpers';
import { openSignedIn, tokenFor } from './test-config';

test.describe.configure({ mode: 'serial' });
test.use({ viewport: { width: 1440, height: 900 } });

const PLAN = '/settings/care-plan';

test('the plan shows the usual week, the family who help and the four places', async ({ page }) => {
  await openSignedIn(page, PLAN);
  const week = page.getByTestId('usual-week');
  await expect(week).toBeVisible();
  await expect(week.getByRole('img', { name: 'Nina, Monday morning: School' })).toBeVisible();
  await expect(week.getByRole('img', { name: 'Nina, Tuesday afternoon: Oma and Opa at ours' })).toBeVisible();
  await expect(week.getByRole('img', { name: 'Nina, Wednesday afternoon: At Oma and Opa’s' })).toBeVisible();
  await expect(week.getByRole('img', { name: 'Pip, Monday: Daycare, full day' })).toBeVisible();
  await expect(week.getByRole('img', { name: 'Pip, Friday: Home with a parent, full day' })).toBeVisible();

  const helpers = page.getByTestId('helper-card');
  await expect(helpers).toContainText('Oma Rie and Opa Hans');
  await expect(helpers).toContainText('Family who help');
  await expect(helpers).toContainText('Tue at ours, 12:00 to 18:00');
  await expect(helpers).toContainText('Wed at theirs, from 12:30');
  await expect(helpers).toContainText('Thu at theirs, from 12:00');
  await expect(page.getByTestId('next-away')).toContainText('Away 13 Nov');

  const school = page.getByRole('region', { name: 'De Rozenhoek' });
  await expect(school).toContainText('Mon, Tue, Thu, Fri 08:30–15:00 · Wed till 12:30 · Fri group 3 till 12:15');
  await expect(school).toContainText('Holidays and study days from the term calendar');
  await expect(school).toContainText('the side gate');
  await expect(page.getByRole('region', { name: 'Pre-school group' })).toContainText('School holidays, as De Rozenhoek');
  const berkhof = page.getByRole('region', { name: 'De Berkhof' });
  await expect(berkhof).toContainText('24 Dec to 1 Jan · Easter Monday');
  await expect(page.getByRole('region', { name: 'Het Speelhoek' })).toContainText('Picks up at De Rozenhoek');
  await expect(page.getByRole('link', { name: 'Ask Het Speelhoek' })).toHaveAttribute('href', /^mailto:planning@speelhoek\.example/);
  await expect(page.getByTestId('care-status')).toContainText('14 care days a week');
});

test('adding, changing and deleting a place', async ({ page }) => {
  await openSignedIn(page, PLAN);
  await page.getByRole('button', { name: 'Add a place' }).click();
  const dialog = formHost(page, 'Add a place');
  await dialog.getByLabel('Name').fill('Zwemclub');
  await dialog.getByRole('button', { name: 'Nina', exact: true }).click();
  await typeTime(dialog.getByRole('group', { name: 'Hours, row 1' }), 'From', '16:00');
  await typeTime(dialog.getByRole('group', { name: 'Hours, row 1' }), 'To', '17:30');
  await dialog.getByLabel('Pick-up note').fill('the blue door');
  await dialog.getByRole('button', { name: 'Add place' }).click();
  await expectFormClosed(dialog);

  const card = page.getByRole('region', { name: 'Zwemclub' });
  await expect(card).toContainText('Mon to Fri 16:00–17:30');
  await expect(card).toContainText('the blue door');
  await expect(card).toContainText('No closed days entered');

  await card.getByRole('button', { name: 'Change Zwemclub' }).click();
  const edit = formHost(page, 'Change Zwemclub');
  await edit.getByLabel('Name').fill('Zwemschool');
  await edit.getByRole('button', { name: 'Add closed days' }).click();
  const closed = edit.getByRole('group', { name: 'Closed days, row 1' });
  await pickDay(page, closed, 'Closed from', '2026-12-24');
  await pickDay(page, closed, 'Closed to', '2027-01-01', true);
  await closed.getByLabel('Label').fill('Christmas');
  await edit.getByRole('button', { name: 'Save place' }).click();
  await expectFormClosed(edit);
  const renamed = page.getByRole('region', { name: 'Zwemschool' });
  await expect(renamed).toContainText('24 Dec to 1 Jan');

  await renamed.getByRole('button', { name: 'Change Zwemschool' }).click();
  const remove = formHost(page, 'Change Zwemschool');
  await remove.getByRole('button', { name: 'Delete place' }).click();
  await remove.getByRole('button', { name: 'Yes, delete' }).click();
  await expectFormClosed(remove);
  await expect(page.getByRole('region', { name: 'Zwemschool' })).toHaveCount(0);
});

test('a place that rules still use cannot be deleted', async ({ page }) => {
  await openSignedIn(page, PLAN);
  await page.getByRole('button', { name: 'Change De Rozenhoek' }).click();
  const dialog = formHost(page, 'Change De Rozenhoek');
  await dialog.getByRole('button', { name: 'Delete place' }).click();
  await dialog.getByRole('button', { name: 'Yes, delete' }).click();
  await expect(dialog.getByRole('alert')).toContainText('Rules still use this place');
  await dialog.getByRole('button', { name: 'Cancel' }).click();
  await expect(page.getByRole('region', { name: 'De Rozenhoek' })).toBeVisible();
});

test('adults add away days on the Away card', async ({ page, request }) => {
  await openSignedIn(page, PLAN);
  await page.getByRole('button', { name: 'Add away days' }).click();
  const dialog = formHost(page, 'Away days');
  await pickDay(page, dialog, 'From', '2027-05-03');
  await pickDay(page, dialog, 'To', '2027-05-07', true);
  const saved = page.waitForResponse((r) => r.url().includes('/api/care/away') && r.request().method() === 'POST');
  await dialog.getByRole('button', { name: 'Save away days' }).click();
  const response = await saved;
  expect(response.status()).toBe(201);
  const body = (await response.json()) as { id?: string };
  await expectFormClosed(dialog);
  if (body.id) await request.delete(`/api/care/away/${body.id}`, { headers: { Authorization: await tokenFor(request) } });
});

for (const theme of ['light', 'dark'] as const) {
  for (const size of [{ label: '1440', width: 1440, height: 900 }, { label: '375', width: 375, height: 812 }] as const) {
    test(`axe: the plan at ${size.label} px, ${theme}`, async ({ page }) => {
      await page.addInitScript((value) => {
        window.localStorage.setItem('harbour-settings', JSON.stringify({ state: { theme: value, density: 'comfortable' }, version: 1 }));
      }, theme);
      await page.setViewportSize({ width: size.width, height: size.height });
      await openSignedIn(page, PLAN);
      await expect(page.getByTestId('usual-week')).toBeVisible();
      await expect(page.getByRole('region', { name: 'Het Speelhoek' })).toBeVisible();
      await page.evaluate(() => document.fonts.ready);
      const results = await new AxeBuilder({ page }).analyze();
      const serious = results.violations.filter((v) => v.impact === 'serious' || v.impact === 'critical').map((v) => `${v.id}: ${v.nodes.map((n) => n.target.join(' ')).join('; ')}`);
      expect(serious).toEqual([]);
      await page.getByRole('button', { name: 'Change De Berkhof' }).click();
      const changeDialog = formHost(page, 'Change De Berkhof');
      await expect(changeDialog).toBeVisible();
      // The modal fades in over 300 ms; axe measures contrast against what is drawn, so it waits for the fade to end.
      await expect.poll(() => changeDialog.evaluate((el) => { for (let node: Element | null = el; node; node = node.parentElement) if (getComputedStyle(node).opacity !== '1') return false; return true; })).toBe(true);
      const dialogResults = await new AxeBuilder({ page }).analyze();
      const dialogSerious = dialogResults.violations.filter((v) => v.impact === 'serious' || v.impact === 'critical').map((v) => `${v.id}: ${v.nodes.map((n) => n.target.join(' ')).join('; ')}`);
      expect(dialogSerious).toEqual([]);
    });
  }
}
