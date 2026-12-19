/**
 * @file a11y-sweep.spec.ts
 * @description The axe sweep of every route, in light and dark, at desktop (1440x900) and phone (390x844) width: no serious or critical problems anywhere. The signed-out screens (sign-in, an unknown invitation, the claim page) are included. Read-only.
 *
 * The PWA and offline states are scanned too (the last describe): the update banner (a changed worker is installed and waits), the install hint (iOS Safari, not installed), the offline banner, and "Not on this device yet" in Calendar, in both themes at phone width.
 *
 * A route file added to src/routes needs a row in ROUTES (the first test lists the route files and fails for a missing one).
 */
import AxeBuilder from '@axe-core/playwright';
import { devices, expect, test, type Page } from '@playwright/test';
import { appendFileSync, existsSync, readFileSync, readdirSync, writeFileSync } from 'node:fs';
import { TIMEOUTS, login, openSignedIn } from './test-config';
import { OWN_PORT, distFor } from './ports';


/** Every route file of src/routes with a path to open. */
const ROUTES: Record<string, string> = {
  '__root.tsx': '/',
  'index.tsx': '/',
  'mail.tsx': '/mail',
  'mail.index.tsx': '/mail',
  'mail.$box.tsx': '/mail/inbox',
  'mail.$box.$threadId.tsx': '/mail/inbox/none',
  'mail.folders.$folderId.tsx': '/mail/folders/none',
  'mail.folders.$folderId.$threadId.tsx': '/mail/folders/none/none',
  'mail.search.tsx': '/mail/search?q=sports',
  'mail.rules.tsx': '/mail/rules',
  'mail.drafts.tsx': '/mail/drafts',
  'mail.scheduled.tsx': '/mail/scheduled',
  'mail.waiting.tsx': '/mail/waiting',
  'mail.replies.tsx': '/mail/replies',
  // A mailto: link opens a new draft and hands over to the compose page, scanned through its own row; visiting it here would leave a draft behind.
  'mail.compose.index.tsx': '/mail/compose/none',
  'mail.compose.$draftId.tsx': '/mail/compose/none',
  'mail.print.$threadId.tsx': '/mail/print/none',
  'calendar.tsx': '/calendar',
  'calendar_.deleted.tsx': '/calendar/deleted',
  'contacts.tsx': '/contacts',
  'contacts.index.tsx': '/contacts',
  'contacts.new.tsx': '/contacts/new',
  'contacts.duplicates.tsx': '/contacts/duplicates',
  // The redirect files of the Care, Meals and Family sections and Today that were.
  'care.$.tsx': '/care',
  'meals.tsx': '/meals',
  'family.$.tsx': '/family/meals',
  'today.tsx': '/today',
  'home.tsx': '/home',
  'settings.index.tsx': '/settings',
  'settings.$section.tsx': '/settings/appearance',
  'invite.$token.tsx': '/invite/not-a-real-token',
  'suite.callback.tsx': '/suite/callback',
  'answer.$token.tsx': '/answer/not-a-token',
  'claim.$token.tsx': '/claim/not-a-token',
  'onboarding.tsx': '/onboarding',
};

/** The settings pages, each scanned. */
const SETTINGS_PAGES = ['account', 'appearance', 'notifications', 'shortcuts', 'mail-accounts', 'mail-list', 'calendars', 'sharing', 'week', 'people', 'care-plan', 'connectors', 'devices', 'security', 'storage', 'backups'];

/** The routes scanned without a session. */
const SIGNED_OUT = ['/', '/invite/not-a-real-token', '/suite/callback', '/answer/not-a-token', '/claim/not-a-token'];

const { defaultBrowserType: _browser, ...IPHONE } = devices['iPhone 13'];
void _browser;

const SIZES = [
  { label: 'desktop', use: { viewport: { width: 1440, height: 900 } } },
  { label: 'phone', use: { ...IPHONE, viewport: { width: 390, height: 844 } } },
] as const;

const THEMES = ['light', 'dark'] as const;

async function serious(page: Page): Promise<string[]> {
  await page.evaluate(() => document.fonts.ready);
  const results = await new AxeBuilder({ page }).analyze();
  return results.violations
    .filter((v) => v.impact === 'serious' || v.impact === 'critical')
    .map((v) => `${v.id}: ${v.help} (${v.nodes.map((n) => `${n.target.join(' ')} ${n.any[0]?.message ?? ''}`).join('; ')})`);
}

/** Sets the theme the way the settings store keeps it, before the app starts. */
async function useTheme(page: Page, theme: (typeof THEMES)[number]): Promise<void> {
  await page.addInitScript((value) => {
    window.localStorage.setItem('harbour-settings', JSON.stringify({ state: { theme: value, density: 'comfortable' }, version: 1 }));
  }, theme);
}

test('every route file has a row in ROUTES', () => {
  const files = readdirSync('src/routes').filter((name) => name.endsWith('.tsx'));
  expect(files.filter((name) => !(name in ROUTES))).toEqual([]);
});

for (const size of SIZES) {
  for (const theme of THEMES) {
    test.describe(`${size.label}, ${theme}`, () => {
      test.use(size.use);

      test('signed-in routes have no serious accessibility problems', async ({ page }) => {
        test.setTimeout(300_000);
        await useTheme(page, theme);
        const paths = [...Object.values(ROUTES).filter((path) => !SIGNED_OUT.includes(path) && path !== '/'), ...SETTINGS_PAGES.map((p) => `/settings/${p}`)];
        const problems: string[] = [];
        for (const path of new Set(paths)) {
          // The family home page has no shell, so its own lanes are what is waited for.
          if (path.startsWith('/home')) {
            await page.goto(path);
            await page.getByTestId('home-lanes').waitFor({ timeout: TIMEOUTS.login });
          } else if (path === '/onboarding') {
            // The onboarding card has no shell either.
            await page.goto(path);
            await page.getByRole('heading', { level: 1 }).first().waitFor({ timeout: TIMEOUTS.login });
          } else await openSignedIn(page, path);
          await page.waitForLoadState('networkidle');
          for (const problem of await serious(page)) problems.push(`${path}: ${problem}`);
        }
        expect(problems).toEqual([]);
      });

      test.describe('signed out', () => {
        test.use({ storageState: { cookies: [], origins: [] } });

        test('the public screens have no serious accessibility problems', async ({ page }) => {
          await useTheme(page, theme);
          const problems: string[] = [];
          for (const path of SIGNED_OUT) {
            await page.goto(path);
            await page.getByRole('heading', { level: 1 }).first().waitFor({ timeout: TIMEOUTS.login });
            for (const problem of await serious(page)) problems.push(`${path}: ${problem}`);
          }
          expect(problems).toEqual([]);
        });
      });
    });
  }
}

/** The phone screens of the mail, writing, contacts and settings pass: every control a finger meets is 44 px in both directions. */
const TARGET_SCREENS = ['/mail/inbox', '/contacts', '/contacts/new', '/settings', '/settings/appearance'];

test.describe('phone touch targets', () => {
  test.use({ ...IPHONE, viewport: { width: 375, height: 812 } });

  test('buttons, links and fields of the header, the tab bar and the mail, contacts and settings screens are at least 44 px', async ({ page }) => {
    test.setTimeout(120_000);
    const small: string[] = [];
    for (const path of TARGET_SCREENS) {
      await openSignedIn(page, path);
      await page.waitForLoadState('networkidle');
      const found = await page.evaluate(() => {
        const out: string[] = [];
        const controls = document.querySelectorAll<HTMLElement>('header button, header a[href], nav a[href], main button, main a[href], main input:not([type=hidden]):not(.sr-only), main select, main textarea, [role=toolbar] button');
        for (const element of controls) {
          const box = element.getBoundingClientRect();
          if (box.width === 0 || box.height === 0 || element.closest('[hidden], [aria-hidden=true]')) continue;
          if (element.matches('p a, li a:not([class]), a.sr-only, .sr-only, [type=checkbox], [role=switch]')) continue;
          if (box.width < 43.5 || box.height < 43.5) out.push(`${element.tagName.toLowerCase()} "${(element.getAttribute('aria-label') ?? element.textContent ?? '').trim().slice(0, 30)}" ${Math.round(box.width)}x${Math.round(box.height)}`);
        }
        return out;
      });
      for (const item of found) small.push(`${path}: ${item}`);
    }
    expect(small).toEqual([]);
  });
});

/** The PWA and offline states a person meets on a phone: each is brought up for real, then scanned. */
for (const theme of THEMES) {
  test.describe(`phone PWA and offline states, ${theme}`, () => {
    test.use({ ...IPHONE, viewport: { width: 390, height: 844 } });

    test('the install hint on iOS Safari has no serious accessibility problems', async ({ page }) => {
      await useTheme(page, theme);
      await openSignedIn(page, '/calendar');
      const hint = page.getByTestId('install-hint');
      await expect(hint).toBeVisible();
      expect(await serious(page)).toEqual([]);
    });

    test('the offline banner and "Not on this device yet" have no serious accessibility problems', async ({ page, context }) => {
      test.setTimeout(90_000);
      await useTheme(page, theme);
      await openSignedIn(page, '/calendar');
      await page.waitForFunction(() => navigator.serviceWorker.controller !== null);
      await page.reload();
      await expect(page.getByTestId('calendar-phone')).toBeVisible();
      await context.setOffline(true);
      try {
        await expect(page.getByTestId('server-banner')).toHaveText('Offline · changes are kept');
        expect(await serious(page)).toEqual([]);
        // A week the device has never held: five weeks on is past the four it keeps.
        for (let step = 0; step < 6; step += 1) await page.getByRole('button', { name: 'Next week' }).click();
        await expect(page.getByText('Not on this device yet', { exact: false })).toBeVisible();
        expect(await serious(page)).toEqual([]);
      } finally {
        await context.setOffline(false);
      }
    });
  });
}

/**
 * The update banner needs a service worker that changed. The worker's backend serves its own copy of the production build, and the worker file there is appended to on disk, so the browser's update check finds a new version, installs it and waits: the banner is on screen for real. Both themes in one test, because the file is shared.
 */
test.describe('the update banner', () => {
  // This worker's backend serves its own copy of the build (e2e/ports.ts), so changing it reaches no other worker's pages.
  const WORKER = `${distFor(OWN_PORT)}/sw.js`;
  test.use({ ...IPHONE, viewport: { width: 390, height: 844 }, storageState: { cookies: [], origins: [] } });
  test.skip(!existsSync(WORKER), 'no production build in frontend/dist');

  test('has no serious accessibility problems in either theme', async ({ page }) => {
    test.setTimeout(120_000);
    const original = readFileSync(WORKER);
    const problems: string[] = [];
    try {
      await useTheme(page, 'light');
      await login(page);
      await page.waitForFunction(() => navigator.serviceWorker.controller !== null);
      appendFileSync(WORKER, '\n// a new version\n');
      await page.evaluate(async () => {
        await (await navigator.serviceWorker.getRegistration())?.update();
      });
      const banner = page.getByTestId('update-banner');
      await expect(banner).toBeVisible({ timeout: 30_000 });
      await expect(banner.getByRole('button', { name: 'Reload' })).toBeVisible();
      for (const problem of await serious(page)) problems.push(`light: ${problem}`);
      // The waiting worker stays waiting across a reload, so the banner comes back in the dark theme.
      await page.evaluate(() => window.localStorage.setItem('harbour-settings', JSON.stringify({ state: { theme: 'dark', density: 'comfortable' }, version: 1 })));
      await page.reload();
      await expect(page.getByTestId('update-banner')).toBeVisible({ timeout: 30_000 });
      for (const problem of await serious(page)) problems.push(`dark: ${problem}`);
      expect(problems).toEqual([]);
    } finally {
      writeFileSync(WORKER, original);
    }
  });
});
