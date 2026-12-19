/**
 * @file care-sheets-visual.spec.ts
 * @description Add care (1440 px, the dialog over Settings › Care plan), in light. What varies between runs is hidden by e2e/visual-mask.css (avatars, the sync status line) and a mask over the tools pill and the clay pictures. Baselines come from the Playwright container only (make e2e-visual-update); the screens are compared by eye (docs/design/README.md). Each shot is also written to the folder in HARBOUR_SHOTS when it is set, for that comparison.
 */
import { expect, test, type Page } from '@playwright/test';
import { formHost } from './care-helpers';
import { pickDay } from './picker-helpers';
import { openSignedIn } from './test-config';

const STYLE = 'e2e/visual-mask.css';
const SHOTS = process.env.HARBOUR_SHOTS ?? '';

test.describe.configure({ mode: 'serial' });

async function settle(page: Page): Promise<void> {
  await page.evaluate(() => document.fonts.ready);
  await page.waitForTimeout(700);
}

function masks(page: Page) {
  return [page.getByRole('toolbar', { name: 'Tools' }), page.locator('[data-picture]')];
}

async function shoot(page: Page, name: string): Promise<void> {
  await settle(page);
  if (SHOTS) await page.screenshot({ path: `${SHOTS}/${name}.png` });
  await expect(page).toHaveScreenshot(`${name}.png`, { stylePath: STYLE, mask: masks(page), maxDiffPixels: 400 });
}

// One theme each: the sheets are the same in dark apart from tokens, which the plan and mail shots already cover.
for (const theme of ['light'] as const) {
  test.describe(theme, () => {
    test.beforeEach(async ({ page }) => {
      await page.addInitScript((value) => {
        window.localStorage.setItem('harbour-settings', JSON.stringify({ state: { theme: value, density: 'comfortable' }, version: 1 }));
        window.localStorage.setItem('harbour-navigation', JSON.stringify({ state: { sidePanelOpen: false }, version: 1 }));
      }, theme);
    });

    test(`Add care desktop, ${theme}`, { tag: '@visual' }, async ({ page }) => {
      await page.setViewportSize({ width: 1440, height: 920 });
      await openSignedIn(page, '/settings/care-plan');
      await page.getByRole('button', { name: 'Add care' }).first().click();
      const dialog = formHost(page, 'Add care');
      await pickDay(page, dialog, 'First day', '2027-01-04');
      await pickDay(page, dialog, 'Last day (optional)', '2027-07-09');
      const grid = dialog.getByRole('group', { name: 'Which half days' });
      await grid.getByRole('button', { name: 'Tuesday morning' }).click();
      await grid.getByRole('button', { name: 'Thursday morning' }).click();
      await expect(dialog.getByTestId('care-preview')).toContainText('asked on save');
      // The dialog scrolls to the control that was clicked last; the shot is taken from its top so both themes show the same part.
      await page.evaluate(() => document.querySelectorAll('[role="dialog"], [role="dialog"] *').forEach((el) => { el.scrollTop = 0; }));
      await shoot(page, `add-care-desktop-${theme}`);
    });
  });
}
