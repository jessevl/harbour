/**
 * @file care-visual.spec.ts
 * @description Settings › Care plan (the care week is in the calendar: care-calendar.spec.ts), at 1440 px and on the phone at 375 px, (desktop in light and dark, phone in light), for the seed week of 9 November. What varies between runs is hidden by e2e/visual-mask.css (avatars, the sync status line) and a mask over the tools pill, the gap count in the pane and the clay pictures; the care status line stays, because what it says is part of the screen. Baselines come from the Playwright container only (make e2e-visual-update); the screen is compared by eye (docs/design/README.md).
 */
import { expect, test, type Page } from '@playwright/test';
import { openSignedIn } from './test-config';

const STYLE = 'e2e/visual-mask.css';

test.describe.configure({ mode: 'serial' });

async function settle(page: Page): Promise<void> {
  await expect(page.locator('[data-picture] canvas').first()).toBeVisible();
  await page.evaluate(() => document.fonts.ready);
  await page.waitForTimeout(700);
}

function masks(page: Page) {
  return [page.getByRole('toolbar', { name: 'Tools' }), page.locator('[data-picture]')];
}

const PHONE = { label: 'phone', width: 375, height: 812 } as const;
const DESKTOP = { label: 'desktop', width: 1440, height: 900 } as const;
// Dark only on desktop: the phone's layout is the same in both themes.
const SHOTS = [{ theme: 'light', size: DESKTOP }, { theme: 'dark', size: DESKTOP }, { theme: 'light', size: PHONE }] as const;

for (const { theme, size } of SHOTS) {
  test(`Care plan ${size.label}, ${theme}`, { tag: '@visual' }, async ({ page }) => {
    await page.addInitScript((value) => {
      window.localStorage.setItem('harbour-settings', JSON.stringify({ state: { theme: value, density: 'comfortable' }, version: 1 }));
    }, theme);
    await page.setViewportSize({ width: size.width, height: size.height });
    await openSignedIn(page, '/settings/care-plan');
    await expect(page.getByTestId('usual-week')).toBeVisible();
    await expect(page.getByRole('region', { name: 'Het Speelhoek' })).toBeVisible();
    await settle(page);
    await expect(page).toHaveScreenshot(`care-plan-${size.label}-${theme}.png`, { stylePath: STYLE, mask: masks(page), maxDiffPixels: 400 });
  });
}
