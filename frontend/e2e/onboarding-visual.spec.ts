/**
 * @file onboarding-visual.spec.ts
 * @description Onboarding against the app: the six cards and 2b ("Something else") as 400-wide cards on the page at 1440 px and full screen at 375 px, in light and dark, each with an axe check (no serious or critical problems). The cards are reached the way a reload would: the step and choices are saved with `PUT /api/me/onboarding` and the page is opened again. What varies between runs (the device code, the avatar, the live move row, the clay pictures) is masked. Baselines come from the Playwright container only (make e2e-visual-update); the screens are compared by eye (docs/design/README.md). When HARBOUR_SHOTS names a folder the cards are also written there.
 */
import AxeBuilder from '@axe-core/playwright';
import { expect, test, type Page } from '@playwright/test';
import { mkdirSync } from 'node:fs';
import { join } from 'node:path';
import { START, acceptInvitation, fake, inviteAdult, pageToken, removeInvited } from './onboarding-helpers';

test.use({ storageState: { cookies: [], origins: [] } });

// The household goes back to the seed after each test (onboarding-helpers.ts removeInvited).
test.afterEach(async ({ request }) => removeInvited(request));

const STYLE = 'e2e/visual-mask.css';
const SHOTS = process.env.HARBOUR_SHOTS;

interface Screen {
  name: string;
  step: string;
  choices: Record<string, unknown>;
  heading: string;
}

const OUTLOOK = { mail: 'outlook', calendar: ['same'], contacts: 'move' };
const SCREENS: Screen[] = [
  { name: '1-welcome', step: 'welcome', choices: {}, heading: 'Welcome, Mila.' },
  { name: '2-email', step: 'email', choices: { mail: 'outlook' }, heading: 'Where is your email now?' },
  { name: '3-calendar', step: 'calendar', choices: { mail: 'outlook', calendar: ['same'] }, heading: 'And your calendar?' },
  { name: '4-contacts', step: 'contacts', choices: OUTLOOK, heading: 'And your contacts?' },
  { name: '5-sign-in', step: 'sign-in', choices: OUTLOOK, heading: 'One sign-in for all three.' },
  { name: '6-done', step: 'done', choices: { ...OUTLOOK, finished: ['primary'] }, heading: 'You’re in.' },
];

const VIEWS = [
  { label: '1440', size: { width: 1440, height: 900 } },
  { label: '375', size: { width: 375, height: 812 } },
] as const;
const THEMES = ['light', 'dark'] as const;

async function serious(page: Page): Promise<string[]> {
  await page.evaluate(() => document.fonts.ready);
  const results = await new AxeBuilder({ page }).analyze();
  return results.violations.filter((v) => v.impact === 'serious' || v.impact === 'critical').map((v) => `${v.id}: ${v.help} (${v.nodes.map((n) => n.target.join(' ')).join('; ')})`);
}

// Screenshots kept: every card at 1440 in light, the phone's welcome, email and sign-in cards, and dark for welcome and sign-in. The axe scans run in every combination.
const KEPT = new Set([
  ...['1-welcome', '2-email', '2b-something-else', '3-calendar', '4-contacts', '5-sign-in', '6-done'].map((n) => `${n}-1440-light`),
  ...['1-welcome', '2-email', '5-sign-in'].map((n) => `${n}-375-light`),
  ...['1-welcome', '5-sign-in'].map((n) => `${n}-1440-dark`),
]);

async function snap(page: Page, name: string, key: string): Promise<void> {
  if (!KEPT.has(key)) return;
  await page.evaluate(() => document.fonts.ready);
  await page.locator('[data-picture] canvas').first().waitFor({ state: 'visible', timeout: 10_000 }).catch(() => undefined);
  await page.waitForTimeout(600);
  const card = page.getByTestId('onboarding-card');
  if (SHOTS) {
    mkdirSync(SHOTS, { recursive: true });
    await card.screenshot({ path: join(SHOTS, `${name}.png`) });
  }
  await expect(card).toHaveScreenshot(`${name}.png`, {
    stylePath: STYLE,
    mask: [page.locator('[data-picture]'), page.getByTestId('device-code'), page.getByRole('list', { name: 'What was connected' }), page.locator('[data-avatar]')],
    maxDiffPixels: 800,
  });
}

async function show(page: Page, token: string, screen: Screen): Promise<void> {
  const saved = await page.request.put('/api/me/onboarding', { headers: { Authorization: token }, data: { step: screen.step, status: 'in-progress', choices: screen.choices } });
  expect(saved.ok()).toBe(true);
  await page.goto('/onboarding');
  await expect(page.getByRole('heading', { level: 1, name: screen.heading })).toBeVisible({ timeout: 30_000 });
}

test('the six cards and 2b, are accessible in both themes at 1440 and 375, and look right', { tag: '@visual' }, async ({ page, request }) => {
  test.setTimeout(600_000);
  await page.setViewportSize({ width: 1440, height: 900 });
  const path = await inviteAdult(request);
  await acceptInvitation(page, path);
  const token = await pageToken(page);

  // Connect Mila's Outlook once, so the Done card has something to show; the code is approved on the third poll.
  await page.getByRole('button', { name: START }).click();
  await page.getByRole('button', { name: /^Outlook or Hotmail/ }).click();
  await page.getByRole('button', { name: 'Continue' }).click();
  await page.getByRole('button', { name: 'Continue' }).click();
  await page.getByRole('radio', { name: /Move them into Harbour/ }).click();
  await page.getByRole('button', { name: 'Continue' }).click();
  await expect(page.getByRole('heading', { level: 1, name: 'You’re in.' })).toBeVisible({ timeout: 90_000 });
  await expect(page.getByRole('list', { name: 'What was connected' }).getByText('Moved from Outlook')).toBeVisible({ timeout: 90_000 });
  // The sign-in card needs a code that stays open while it is looked at.
  await fake(request, 'microsoft', 'hold');

  const problems: string[] = [];
  for (const theme of THEMES) {
    for (const view of VIEWS) {
      await page.setViewportSize(view.size);
      await page.evaluate((value) => window.localStorage.setItem('harbour-settings', JSON.stringify({ state: { theme: value, density: 'comfortable' }, version: 1 })), theme);
      for (const screen of SCREENS) {
        await show(page, token, screen);
        for (const problem of await serious(page)) problems.push(`${screen.name} ${view.label} ${theme}: ${problem}`);
        await snap(page, `${screen.name}-${view.label}-${theme}`, `${screen.name}-${view.label}-${theme}`);
      }

      // 2b: Something else, with the provider found.
      await show(page, token, { name: '2b', step: 'email', choices: { mail: 'other' }, heading: 'Where is your email now?' });
      await page.getByRole('button', { name: 'Continue' }).click();
      await page.getByLabel('Email address').fill('mila@fastmail.fake.harbour.test');
      await expect(page.getByTestId('found-provider')).toBeVisible();
      await page.getByLabel('Password for this address').fill('a password');
      // Continue fades from its disabled look when the password arrives; axe must not read it mid-fade.
      await expect(page.getByRole('button', { name: 'Continue' })).toBeEnabled();
      await page.waitForTimeout(500);
      for (const problem of await serious(page)) problems.push(`2b ${view.label} ${theme}: ${problem}`);
      await snap(page, `2b-something-else-${view.label}-${theme}`, `2b-something-else-${view.label}-${theme}`);
    }
  }
  await fake(request, 'microsoft', 'approve');
  expect(problems).toEqual([]);
});
