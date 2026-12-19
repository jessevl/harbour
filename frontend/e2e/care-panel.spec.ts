/**
 * @file care-panel.spec.ts
 * @description The care and dinner forms against the real seeded backend, with the clock on the seed's Monday. Add care opens from Settings › Care plan as a dialog (Settings has no side panel) with the half-day grid and, beside it, the preview inside it and no sideways scroll (a screenshot is attached to the report), and Escape closes it with nothing saved; the calendar's dinner "Move to another day…" opens in the calendar's own panel and Back leaves it. Nothing is saved: the spec only opens and leaves the forms (Saturday's dinner is put back).
 */
import { expect, test } from '@playwright/test';
import { listMeals, restoreMeals, setMeal } from './meal-helpers';
import { pickDay } from './picker-helpers';
import { openSignedIn, pinClock } from './test-config';

test.use({ viewport: { width: 1440, height: 900 } });

const SATURDAY = '2026-11-14';

test('Add care opens from the care plan as a dialog, with the half-day grid and the preview inside it', async ({ page }, testInfo) => {
  await openSignedIn(page, '/settings/care-plan');
  await pinClock(page);
  await expect(page.getByTestId('care-status')).toBeVisible();
  await page.getByTestId('care-plan').getByRole('button', { name: 'Add care' }).first().click();
  const dialog = page.getByRole('dialog');
  const form = dialog.getByTestId('add-care');
  await expect(form).toBeVisible();
  const grid = form.getByRole('group', { name: 'Which half days' });
  await pickDay(page, form, 'First day', '2027-01-04');
  await grid.getByRole('button', { name: 'Tuesday morning' }).click();
  await expect(form.getByTestId('care-preview')).toBeVisible();
  await page.evaluate(() => document.fonts.ready);

  const box = await dialog.boundingBox();
  const gridBox = await grid.boundingBox();
  expect(gridBox && box && gridBox.x >= box.x && gridBox.x + gridBox.width <= box.x + box.width).toBe(true);
  expect(await form.evaluate((el) => el.scrollWidth <= el.clientWidth)).toBe(true);
  // The dialog is wide enough for the preview to sit beside the fields, inside it.
  const previewBox = await form.getByLabel('Preview').boundingBox();
  expect(previewBox && gridBox && box && previewBox.x > gridBox.x + gridBox.width && previewBox.x + previewBox.width <= box.x + box.width).toBe(true);
  await testInfo.attach('add-care-dialog', { body: await page.screenshot(), contentType: 'image/png' });

  await page.keyboard.press('Escape');
  await expect(dialog).toHaveCount(0);
  await expect(page).toHaveURL(/\/settings\/care-plan$/);
});

test('Calendar: Move to another day opens in the calendar panel, and Back leaves it', async ({ page, request }) => {
  const before = await listMeals(request);
  await setMeal(request, SATURDAY, { date: SATURDAY, dish: 'Spec soup', cook: before.find((m) => m.cook)?.cook ?? '' });
  try {
    // The Family band starts collapsed for a person; the dinner row is in it.
    await page.addInitScript(() => window.localStorage.setItem('harbour-calendar-prefs', JSON.stringify({ state: { familyOpen: true, secondZone: '' }, version: 1 })));
    await openSignedIn(page, '/calendar');
    await pinClock(page);
    await page.getByRole('button', { name: 'Today', exact: true }).first().click();
    // The side panel (a floating pane over the right-hand days at this width) is left closed: the menu's Move opens it, and open it would cover Saturday's dinner.
    await page.getByRole('button', { name: /^Dinner Spec soup/ }).first().click({ button: 'right' });
    await page.getByRole('menuitem', { name: 'Move to another day…' }).click();
    await expect(page.getByRole('heading', { name: 'Move dinner to another day' })).toBeVisible();
    // No dialog of its own: the form is the panel's (the floating panel is itself the one overlay at this width).
  await expect(page.locator('[role="dialog"]:not([data-testid="side-panel-overlay"])')).toHaveCount(0);
    await page.getByRole('button', { name: 'Back', exact: true }).click();
    await expect(page.getByRole('heading', { name: 'Move dinner to another day' })).toHaveCount(0);
  } finally {
    await restoreMeals(request, before, [SATURDAY]);
  }
});
