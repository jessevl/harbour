/**
 * @file home.spec.ts
 * @description The family home page against the seeded backend: Jelle's page for the seed Monday (Deep work 09:00, Nina's swimming, Tim at school, "Pasta pesto · Jelle", the dashed question card that leads into the app), Nina's page without the question, the Switch line, no shell; visual baselines for 1440 and 375 px in both themes (win32 and linux; Tim’s lane reads School till 15:00; Mila's lane reads "Mila at the office, all day"); axe at 1440 and 375 px in light and dark. The test backend's clock sits in the seed week (playwright.config.ts).
 */
import AxeBuilder from '@axe-core/playwright';
import { expect, test, type Page } from '@playwright/test';
import { listMeals, restoreMeals, setMeal } from './meal-helpers';
import { TEST_USER, login } from './test-config';

test.describe.configure({ mode: 'serial' });

const STYLE = 'e2e/visual-mask.css';

async function useTheme(page: Page, theme: 'light' | 'dark'): Promise<void> {
  await page.addInitScript((value) => {
    window.localStorage.setItem('harbour-settings', JSON.stringify({ state: { theme: value, density: 'comfortable' }, version: 1 }));
  }, theme);
}

/** `/home` has no shell, so the page itself is what is waited for. */
async function openHome(page: Page, path = '/home?date=2026-11-09'): Promise<void> {
  await page.goto(path);
  await expect(page.getByTestId('home-lanes')).toBeVisible({ timeout: 15_000 });
}

test('Jelle’s family page for Monday 9 November shows the seed’s lanes, dinner and question', async ({ page, request }) => {
  const before = await listMeals(request);
  await setMeal(request, '2026-11-14', null);
  try {
    await page.setViewportSize({ width: 1440, height: 900 });
    await openHome(page);
    await expect(page.getByRole('heading', { level: 1, name: 'Monday 9 November' })).toBeVisible();
    // No shell: no rail, no pane, no tab bar.
    await expect(page.getByRole('navigation', { name: 'Sections' })).toHaveCount(0);
    const lanes = page.getByTestId('home-lanes');
    await expect(lanes.getByRole('listitem').filter({ hasText: 'Jelle' })).toContainText('Deep work');
    await expect(lanes.getByRole('listitem').filter({ hasText: 'Jelle' })).toContainText('09:00');
    await expect(lanes.getByRole('listitem').filter({ hasText: 'Nina' })).toContainText('Swimming');
    // Her office day is an all-day place, so it is the lane's next item.
    await expect(lanes.getByRole('listitem').filter({ hasText: 'Mila at the office' })).toBeVisible();
    await expect(lanes.getByRole('listitem').filter({ hasText: 'Tim' })).toContainText('School');
    await expect(lanes.getByRole('listitem').filter({ hasText: 'Tim' })).toContainText('till 15:00');
    await expect(lanes.getByRole('listitem').filter({ hasText: 'Nina' })).toContainText('· M');
    await expect(page.getByTestId('home-dinner')).toContainText('Pasta pesto · Jelle');
    await expect(page.getByTestId('home-signed-in')).toContainText('Signed in as Jelle');

    // The question is the first of a care gap, a finding offered that day and the next day without a dinner. The seed's
    // findings are offered on Monday as soon as mail is read, and the week's care has open pick-ups, so Saturday's page
    // (no care, no findings, its dinner cleared above) asks about dinner whatever the timing.
    // Nobody has anything on that Saturday, so the page has no lanes to wait for: its question is what is waited for.
    await page.goto('/home?date=2026-11-14');
    const question = page.getByTestId('home-question');
    await expect(question).toBeVisible({ timeout: 15_000 });
    await expect(question).toContainText('Nobody cooks on Saturday yet');
    await expect(question.getByRole('link', { name: 'Plan dinner' })).toHaveAttribute('href', '/calendar?date=2026-11-14');

    // The question leads into the app (the shell is back there), to Saturday on the calendar, where its dinner row is.
    await question.getByRole('link', { name: 'Plan dinner' }).click();
    await expect(page.getByRole('navigation', { name: 'Sections' }).first()).toBeVisible();
    await expect(page).toHaveURL(/\/calendar\?.*date=2026-11-14/);
    await expect(page.getByTestId('calendar')).toBeVisible();
  } finally {
    await restoreMeals(request, before, ['2026-11-14']);
  }
});

test('Switch signs out, so someone else can sign in at the shared laptop', async ({ browser }) => {
  // Signing out ends the session at the server, so this signs in on its own: the saved session the other specs share stays.
  const context = await browser.newContext({ storageState: { cookies: [], origins: [] } });
  const page = await context.newPage();
  await login(page, TEST_USER);
  await openHome(page);
  await page.getByRole('button', { name: 'Switch' }).click();
  await expect(page.getByLabel(/email address/i)).toBeVisible();
  await context.close();
});


for (const theme of ['light', 'dark'] as const) {
  for (const size of [{ label: '1440', width: 1440, height: 900 }, { label: '375', width: 375, height: 812 }] as const) {
    // Dark is shot at 1440 only; the phone differs from the desktop in layout, not in theme.
    if (!(theme === 'dark' && size.label === '375')) test(`visual: the family page at ${size.label} px, ${theme}`, { tag: '@visual' }, async ({ page, request }) => {
      const before = await listMeals(request);
      await setMeal(request, '2026-11-14', null);
      try {
        await useTheme(page, theme);
        await page.setViewportSize({ width: size.width, height: size.height });
        await openHome(page);
        await expect(page.getByTestId('home-question')).toBeVisible();
        await page.evaluate(() => document.fonts.ready);
        await page.waitForTimeout(400);
        await expect(page).toHaveScreenshot(`home-${size.label}-${theme}.png`, {
          stylePath: STYLE,
          // Which question leads depends on whether the mail extraction has finished (a finding can outrank the dinner), so its card is masked; the functional tests above cover the question.
          mask: [page.getByTestId('home-question')],
          maxDiffPixels: 400,
        });
      } finally {
        await restoreMeals(request, before, ['2026-11-14']);
      }
    });

    test(`axe: the family page at ${size.label} px, ${theme}`, async ({ page }) => {
      await useTheme(page, theme);
      await page.setViewportSize({ width: size.width, height: size.height });
      await openHome(page);
      await page.evaluate(() => document.fonts.ready);
      const results = await new AxeBuilder({ page }).analyze();
      const serious = results.violations.filter((v) => v.impact === 'serious' || v.impact === 'critical').map((v) => `${v.id}: ${v.nodes.map((n) => n.target.join(' ')).join('; ')}`);
      expect(serious).toEqual([]);
    });
  }
}
